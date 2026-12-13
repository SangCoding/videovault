package handlers

import (
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"hidevideo/backend/database"
	"hidevideo/backend/models"
	"hidevideo/backend/utils"

	"github.com/gin-contrib/sessions"
	"github.com/gin-gonic/gin"
)

// GetLibraries 视频库列表；普通用户不返回服务器绝对路径。
func GetLibraries(c *gin.Context) {
	var libraries []models.VideoLibrary
	if err := database.DB.Order("name ASC").Find(&libraries).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "获取视频库失败", "code": "QUERY_FAILED"})
		return
	}

	role := "member"
	if s := sessions.Default(c); s != nil {
		if r, ok := s.Get("role").(string); ok && r != "" {
			role = r
		}
	}

	result := make([]gin.H, 0, len(libraries))
	for _, lib := range libraries {
		item := gin.H{"id": lib.ID, "name": lib.Name}
		if role == "admin" {
			item["path"] = lib.Path
		}
		result = append(result, item)
	}
	c.JSON(http.StatusOK, result)
}

// AddLibrary 管理员添加一个视频根目录，并立即扫描其子目录。
func AddLibrary(c *gin.Context) {
	var req struct {
		Name string `json:"name"`
		Path string `json:"path" binding:"required"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "请填写服务器上的目录绝对路径", "code": "PATH_REQUIRED"})
		return
	}

	raw := strings.TrimSpace(req.Path)
	if raw == "" || !filepath.IsAbs(raw) {
		c.JSON(http.StatusBadRequest, gin.H{"error": "路径必须是服务器上的绝对路径", "code": "PATH_INVALID"})
		return
	}

	abs := filepath.Clean(raw)
	if abs == string(os.PathSeparator) {
		c.JSON(http.StatusBadRequest, gin.H{"error": "请选择具体的视频目录，而不是文件系统根目录", "code": "PATH_TOO_BROAD"})
		return
	}
	info, err := os.Stat(abs)
	if err != nil || !info.IsDir() {
		c.JSON(http.StatusBadRequest, gin.H{"error": "目录不存在或不是有效目录", "code": "PATH_NOT_DIR"})
		return
	}
	if resolved, err := filepath.EvalSymlinks(abs); err == nil {
		abs = resolved
	}

	var existing models.VideoLibrary
	if err := database.DB.Where("path = ?", abs).First(&existing).Error; err == nil {
		c.JSON(http.StatusConflict, gin.H{"error": "该目录已添加", "code": "LIBRARY_EXISTS"})
		return
	}

	name := strings.TrimSpace(req.Name)
	if name == "" {
		name = filepath.Base(abs)
	}
	if len([]rune(name)) > 100 {
		name = string([]rune(name)[:100])
	}

	library := models.VideoLibrary{Name: name, Path: abs}
	if err := database.DB.Create(&library).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "添加视频库失败", "code": "CREATE_FAILED"})
		return
	}

	// 添加后立即扫描该根目录下的所有子目录与视频
	job, scanErr := utils.StartScan(library.ID)
	if scanErr != nil && !errors.Is(scanErr, utils.ErrScanRunning) {
		c.JSON(http.StatusCreated, gin.H{
			"library": gin.H{"id": library.ID, "name": library.Name, "path": library.Path},
			"scan":    gin.H{"state": "failed"},
			"warning": "视频库已添加，但扫描启动失败：" + scanErr.Error(),
		})
		return
	}

	scan := gin.H{"state": "running"}
	if job != nil {
		scan = gin.H{"job_id": job.ID, "state": job.State}
	}

	c.JSON(http.StatusCreated, gin.H{
		"library": gin.H{"id": library.ID, "name": library.Name, "path": library.Path},
		"scan":    scan,
	})
}

// ScanLibrary 管理员触发扫描，异步执行并返回任务。
func ScanLibrary(c *gin.Context) {
	libID, err := strconv.ParseUint(c.Param("id"), 10, 32)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "无效的视频库 ID", "code": "BAD_LIBRARY_ID"})
		return
	}

	var library models.VideoLibrary
	if err := database.DB.First(&library, libID).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "视频库不存在", "code": "LIBRARY_NOT_FOUND"})
		return
	}

	job, err := utils.StartScan(library.ID)
	if err == utils.ErrScanRunning {
		c.JSON(http.StatusConflict, gin.H{"error": "该视频库正在扫描", "code": "SCAN_RUNNING"})
		return
	}
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "启动扫描失败", "code": "SCAN_START_FAILED"})
		return
	}

	c.JSON(http.StatusAccepted, gin.H{
		"job_id":     job.ID,
		"state":      job.State,
		"library_id": library.ID,
		"started_at": job.StartedAt,
	})
}

// GetScanStatus 最近一次扫描任务状态
func GetScanStatus(c *gin.Context) {
	libID, err := strconv.ParseUint(c.Param("id"), 10, 32)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "无效的视频库 ID", "code": "BAD_LIBRARY_ID"})
		return
	}

	var job models.ScanJob
	err = database.DB.Where("library_id = ?", libID).Order("id DESC").First(&job).Error
	if err != nil {
		c.JSON(http.StatusOK, gin.H{"state": "idle", "library_id": libID})
		return
	}

	running := utils.IsScanning(uint(libID))
	c.JSON(http.StatusOK, gin.H{
		"library_id":  job.LibraryID,
		"job_id":      job.ID,
		"state":       job.State,
		"running":     running,
		"total":       job.Total,
		"added":       job.Added,
		"updated":     job.Updated,
		"skipped":     job.Skipped,
		"failed":      job.Failed,
		"detail":      job.Detail,
		"started_at":  job.StartedAt,
		"finished_at": job.FinishedAt,
	})
}
