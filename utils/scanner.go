package utils

import (
	"errors"
	"fmt"
	"io/fs"
	"log"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"hidevideo/backend/database"
	"hidevideo/backend/models"
)

// ErrScanRunning 同一库已有扫描任务在运行
var ErrScanRunning = errors.New("该视频库正在扫描")

var (
	scanMu      sync.Mutex
	scanRunning = map[uint]bool{}
)

// StartScan 异步启动一次扫描，立即返回任务对象。
func StartScan(libraryID uint) (*models.ScanJob, error) {
	scanMu.Lock()
	if scanRunning[libraryID] {
		scanMu.Unlock()
		return nil, ErrScanRunning
	}
	scanRunning[libraryID] = true
	scanMu.Unlock()

	job := models.ScanJob{
		LibraryID: libraryID,
		State:     "running",
		StartedAt: time.Now(),
	}
	if err := database.DB.Create(&job).Error; err != nil {
		scanMu.Lock()
		delete(scanRunning, libraryID)
		scanMu.Unlock()
		return nil, err
	}

	go func() {
		defer func() {
			scanMu.Lock()
			delete(scanRunning, libraryID)
			scanMu.Unlock()
			if r := recover(); r != nil {
				log.Printf("[scan] 任务 panic: %v", r)
				finishJob(job.ID, "failed", "扫描异常终止: "+fmt.Sprint(r))
			}
		}()
		runScan(job.ID, libraryID)
	}()

	return &job, nil
}

// IsScanning 判断库是否正在扫描
func IsScanning(libraryID uint) bool {
	scanMu.Lock()
	defer scanMu.Unlock()
	return scanRunning[libraryID]
}

func finishJob(jobID uint, state, detail string) {
	now := time.Now()
	database.DB.Model(&models.ScanJob{}).Where("id = ?", jobID).Updates(map[string]interface{}{
		"state":       state,
		"finished_at": &now,
		"detail":      detail,
	})
}

func runScan(jobID, libraryID uint) {
	var library models.VideoLibrary
	if err := database.DB.First(&library, libraryID).Error; err != nil {
		finishJob(jobID, "failed", "视频库不存在")
		return
	}

	job := models.ScanJob{ID: jobID}
	var added, updated, skipped, failed int
	var total int
	var errLines []string
	seen := make(map[string]bool)

	addErr := func(format string, args ...interface{}) {
		if len(errLines) < 200 {
			errLines = append(errLines, fmt.Sprintf(format, args...))
		}
	}

	lastSave := time.Now()
	saveProgress := func(force bool) {
		if !force && time.Since(lastSave) < 800*time.Millisecond {
			return
		}
		lastSave = time.Now()
		database.DB.Model(&models.ScanJob{}).Where("id = ?", jobID).Updates(map[string]interface{}{
			"total":   total,
			"added":   added,
			"updated": updated,
			"skipped": skipped,
			"failed":  failed,
			"detail":  strings.Join(errLines, "\n"),
		})
	}

	walkErr := filepath.WalkDir(library.Path, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			failed++
			addErr("读取失败 %s: %v", p, err)
			saveProgress(false)
			return nil
		}
		if d.Type()&os.ModeSymlink != 0 {
			if d.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		if d.IsDir() {
			return nil
		}
		if !IsVideoFile(d.Name(), configVideoExts()) {
			return nil
		}

		rel, relErr := filepath.Rel(library.Path, p)
		if relErr != nil {
			failed++
			addErr("路径解析失败 %s: %v", p, relErr)
			return nil
		}
		rel = filepath.ToSlash(rel)
		seen[rel] = true
		total++

		info, statErr := d.Info()
		if statErr != nil {
			failed++
			addErr("读取属性失败 %s: %v", rel, statErr)
			saveProgress(false)
			return nil
		}

		var existing models.Video
		findErr := database.DB.Where("library_id = ? AND relative_path = ?", libraryID, rel).
			First(&existing).Error

		if findErr == nil && existing.Status == "ok" &&
			existing.Size == info.Size() && existing.Mtime == info.ModTime().Unix() {
			skipped++
			EnqueueThumbnail(existing.ID)
			saveProgress(false)
			return nil
		}

		meta, probeErr := ProbeVideo(p, 15*time.Second)
		status := "ok"
		statusDetail := ""
		switch {
		case probeErr == ErrProbeToolMissing:
			statusDetail = "服务器未安装 ffprobe，元数据待补充"
		case probeErr != nil:
			status = "probe_error"
			statusDetail = probeErr.Error()
		case !meta.HasVideo:
			status = "no_video_stream"
			statusDetail = "文件中没有视频流"
		case meta.Width == 0 || meta.Height == 0:
			statusDetail = "无法读取分辨率"
		}

		record := models.Video{
			LibraryID:    libraryID,
			Filename:     info.Name(),
			Filepath:     p,
			RelativePath: rel,
			Size:         info.Size(),
			Mtime:        info.ModTime().Unix(),
			Duration:     meta.Duration,
			Width:        meta.Width,
			Height:       meta.Height,
			Codec:        meta.Codec,
			Status:       status,
			StatusDetail: truncate(statusDetail, 480),
		}

		if findErr == nil {
			updates := map[string]interface{}{
				"filename":      record.Filename,
				"filepath":      record.Filepath,
				"size":          record.Size,
				"mtime":         record.Mtime,
				"duration":      record.Duration,
				"width":         record.Width,
				"height":        record.Height,
				"codec":         record.Codec,
				"status":        record.Status,
				"status_detail": record.StatusDetail,
			}
			// 元数据或文件版本变化后需要重新生成缩略图
			updates["thumb_status"] = thumbStatusFor(status)
			updates["thumb_retry"] = 0
			if err := database.DB.Model(&models.Video{}).Where("id = ?", existing.ID).Updates(updates).Error; err != nil {
				failed++
				addErr("更新索引失败 %s: %v", rel, err)
			} else {
				updated++
				if status == "ok" {
					EnqueueThumbnail(existing.ID)
				}
			}
		} else {
			record.ThumbStatus = thumbStatusFor(status)
			if err := database.DB.Create(&record).Error; err != nil {
				failed++
				addErr("建立索引失败 %s: %v", rel, err)
			} else {
				added++
				if status == "ok" {
					EnqueueThumbnail(record.ID)
				}
			}
		}
		saveProgress(false)
		return nil
	})

	if walkErr != nil {
		addErr("遍历目录中断: %v", walkErr)
		finishJob(jobID, "failed", strings.Join(errLines, "\n"))
		return
	}

	// 标记本轮未出现的记录为 missing，不删除、不影响标签
	markMissing(libraryID, seen)

	state := "done"
	if failed > 0 && added == 0 && updated == 0 {
		state = "failed"
	}
	database.DB.Model(&models.ScanJob{}).Where("id = ?", jobID).Updates(map[string]interface{}{
		"state":       state,
		"total":       total,
		"added":       added,
		"updated":     updated,
		"skipped":     skipped,
		"failed":      failed,
		"detail":      strings.Join(errLines, "\n"),
		"finished_at": time.Now(),
	})
	_ = job
	log.Printf("[scan] 库 %d 完成: total=%d added=%d updated=%d skipped=%d failed=%d",
		libraryID, total, added, updated, skipped, failed)
}

func thumbStatusFor(status string) string {
	if status == "ok" {
		return "pending"
	}
	return "skipped"
}

func markMissing(libraryID uint, seen map[string]bool) {
	var videos []models.Video
	database.DB.Select("id", "relative_path", "status").
		Where("library_id = ? AND status <> ?", libraryID, "missing").
		Find(&videos)

	var toMark []uint
	for _, v := range videos {
		if !seen[v.RelativePath] {
			toMark = append(toMark, v.ID)
		}
	}
	for i := 0; i < len(toMark); i += 500 {
		end := i + 500
		if end > len(toMark) {
			end = len(toMark)
		}
		database.DB.Model(&models.Video{}).Where("id IN ?", toMark[i:end]).
			Update("status", "missing")
	}
}

func configVideoExts() []string {
	return []string{".mp4", ".mkv", ".mov", ".avi", ".ts", ".m4v", ".webm", ".wmv", ".flv"}
}
