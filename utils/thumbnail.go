package utils

import (
	"context"
	"fmt"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"hidevideo/backend/config"
	"hidevideo/backend/database"
	"hidevideo/backend/models"
)

var (
	thumbQueue  chan uint
	thumbOnce   sync.Once
	thumbMu     sync.Mutex
	thumbQueued = make(map[uint]bool)
)

// InitThumbnailQueue 启动缩略图后台队列，并恢复未完成/可重试的任务。
func InitThumbnailQueue() {
	thumbOnce.Do(func() {
		thumbQueue = make(chan uint, 8192)
		workers := config.App.ThumbConcurrency
		if workers < 1 {
			workers = 1
		}
		for i := 0; i < workers; i++ {
			go thumbWorker()
		}
		if !HasFFmpeg() {
			log.Printf("[thumbnail] 未检测到 ffmpeg，缩略图任务会标记失败")
		}
		go func() {
			// 缩略图尺寸/质量升级后，把旧缓存标记为待重建，避免队列满时被永久跳过
			suffix := thumbSuffix()
			var existing []models.Video
			database.DB.Select("id", "thumb_path").
				Where("thumb_status = ? AND thumb_path <> ''", "ok").
				Find(&existing)
			staleIDs := make([]uint, 0, len(existing))
			for _, v := range existing {
				if !strings.HasSuffix(v.ThumbPath, suffix) {
					staleIDs = append(staleIDs, v.ID)
				}
			}
			for i := 0; i < len(staleIDs); i += 500 {
				end := i + 500
				if end > len(staleIDs) {
					end = len(staleIDs)
				}
				database.DB.Model(&models.Video{}).
					Where("id IN ?", staleIDs[i:end]).
					Update("thumb_status", "pending")
			}
			if len(staleIDs) > 0 {
				log.Printf("[thumbnail] 已将 %d 个旧缩略图标记为待重建（%s）", len(staleIDs), suffix)
			}

			// 分批按 ID 游标恢复所有待处理任务
			total := 0
			var lastID uint
			for {
				var batch []models.Video
				database.DB.Select("id").
					Where("id > ? AND thumb_status IN ? AND thumb_retry < ?", lastID, []string{"pending", "failed"}, 3).
					Order("id ASC").Limit(1000).Find(&batch)
				if len(batch) == 0 {
					break
				}
				for _, v := range batch {
					EnqueueThumbnail(v.ID)
					total++
				}
				lastID = batch[len(batch)-1].ID
			}
			if total > 0 {
				log.Printf("[thumbnail] 已排队 %d 个缩略图任务", total)
			}
		}()
	})
}

// EnqueueThumbnail 去重后投递缩略图任务
func EnqueueThumbnail(videoID uint) {
	if videoID == 0 {
		return
	}
	thumbMu.Lock()
	if thumbQueued[videoID] {
		thumbMu.Unlock()
		return
	}
	thumbQueued[videoID] = true
	thumbMu.Unlock()

	select {
	case thumbQueue <- videoID:
	default:
		thumbMu.Lock()
		delete(thumbQueued, videoID)
		thumbMu.Unlock()
		log.Printf("[thumbnail] 队列已满，跳过视频 %d", videoID)
	}
}

func thumbWorker() {
	for id := range thumbQueue {
		func(videoID uint) {
			defer func() {
				thumbMu.Lock()
				delete(thumbQueued, videoID)
				thumbMu.Unlock()
				if r := recover(); r != nil {
					log.Printf("[thumbnail] 视频 %d 处理异常: %v", videoID, r)
				}
			}()
			if err := buildThumbnail(videoID); err != nil {
				log.Printf("[thumbnail] 视频 %d 生成失败: %v", videoID, err)
			}
		}(id)
	}
}

func markThumb(video models.Video, status, path, errMsg string, bumpRetry bool) {
	updates := map[string]interface{}{
		"thumb_status": status,
		"thumb_path":   path,
		"thumb_error":  truncate(errMsg, 480),
	}
	now := time.Now()
	if status == "ok" {
		updates["thumb_updated_at"] = &now
	}
	if bumpRetry {
		updates["thumb_retry"] = video.ThumbRetry + 1
	}
	database.DB.Model(&models.Video{}).Where("id = ?", video.ID).Updates(updates)
}

func buildThumbnail(videoID uint) error {
	var video models.Video
	if err := database.DB.First(&video, videoID).Error; err != nil {
		return err
	}
	if video.ThumbStatus == "ok" && video.ThumbPath != "" && strings.HasSuffix(video.ThumbPath, thumbSuffix()) {
		if _, err := os.Stat(filepath.Join(config.App.CacheDir, video.ThumbPath)); err == nil {
			return nil
		}
	}

	var library models.VideoLibrary
	if err := database.DB.First(&library, video.LibraryID).Error; err != nil {
		return err
	}

	absPath, info, err := ResolveFile(library.Path, video.RelativePath)
	if err != nil {
		markThumb(video, "failed", "", "无法访问视频文件: "+err.Error(), true)
		return err
	}

	fileName := fmt.Sprintf("thumb_%d_%d_%d%s", video.ID, info.Size(), info.ModTime().Unix(), thumbSuffix())
	thumbAbs := filepath.Join(config.App.CacheDir, fileName)
	if _, err := os.Stat(thumbAbs); err == nil {
		markThumb(video, "ok", fileName, "", false)
		return nil
	}

	if !HasFFmpeg() {
		markThumb(video, "failed", "", "服务器未安装 ffmpeg", true)
		return fmt.Errorf("ffmpeg not found")
	}

	// 默认取时长 20% 处，极短视频回退到 0 秒
	seek := 0.0
	if video.Duration > 2 {
		seek = video.Duration * 0.2
		if seek > video.Duration-1 {
			seek = video.Duration - 1
		}
	}

	if err := runFFmpeg(seek, absPath, thumbAbs); err != nil {
		if seek > 0 {
			if err2 := runFFmpeg(0, absPath, thumbAbs); err2 == nil {
				markThumb(video, "ok", fileName, "", false)
				return nil
			}
		}
		markThumb(video, "failed", "", err.Error(), true)
		return err
	}

	// 清理同一视频的历史缩略图
	if matches, globErr := filepath.Glob(filepath.Join(config.App.CacheDir, fmt.Sprintf("thumb_%d_*.jpg", video.ID))); globErr == nil {
		for _, m := range matches {
			if filepath.Base(m) != fileName {
				_ = os.Remove(m)
			}
		}
	}

	markThumb(video, "ok", fileName, "", false)
	return nil
}

func runFFmpeg(seek float64, input, output string) error {
	ctx, cancel := context.WithTimeout(context.Background(), config.App.ThumbTimeout)
	defer cancel()

	scale := fmt.Sprintf("scale=%d:%d:force_original_aspect_ratio=increase,crop=%d:%d",
		config.App.ThumbWidth, config.App.ThumbHeight,
		config.App.ThumbWidth, config.App.ThumbHeight)

	cmd := exec.CommandContext(ctx, "ffmpeg",
		"-hide_banner", "-loglevel", "error",
		"-y",
		"-ss", fmt.Sprintf("%.2f", seek),
		"-i", input,
		"-frames:v", "1",
		"-vf", scale,
		"-q:v", "2",
		output,
	)
	out, err := cmd.CombinedOutput()
	if ctx.Err() == context.DeadlineExceeded {
		return fmt.Errorf("ffmpeg 超时（%s）", config.App.ThumbTimeout)
	}
	if err != nil {
		return fmt.Errorf("ffmpeg 失败: %v %s", err, truncate(strings.TrimSpace(string(out)), 200))
	}
	if _, statErr := os.Stat(output); statErr != nil {
		return fmt.Errorf("缩略图未生成")
	}
	return nil
}

func thumbSuffix() string {
	return fmt.Sprintf("_%dx%d.jpg", config.App.ThumbWidth, config.App.ThumbHeight)
}

func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n] + "…"
}
