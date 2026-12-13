package handlers

import (
	"net/http"
	"os"
	"path/filepath"
	"strconv"

	"hidevideo/backend/config"
	"hidevideo/backend/database"
	"hidevideo/backend/models"

	"github.com/gin-gonic/gin"
)

// GetThumbnail 返回鉴权后的缩略图；未生成时返回 202，失败返回 404。
func GetThumbnail(c *gin.Context) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 32)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "无效的视频 ID", "code": "BAD_VIDEO_ID"})
		return
	}

	var video models.Video
	if err := database.DB.First(&video, id).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "视频不存在", "code": "VIDEO_NOT_FOUND"})
		return
	}

	if !playbackAllowed(c, video.ID) {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "请先登录", "code": "UNAUTHORIZED"})
		return
	}

	switch video.ThumbStatus {
	case "ok":
		// 继续
	case "failed":
		c.JSON(http.StatusNotFound, gin.H{"error": "缩略图生成失败", "code": "THUMB_FAILED"})
		return
	case "skipped":
		c.JSON(http.StatusNotFound, gin.H{"error": "该视频无可用缩略图", "code": "THUMB_SKIPPED"})
		return
	default:
		c.Header("Retry-After", "15")
		c.JSON(http.StatusAccepted, gin.H{"error": "缩略图生成中", "code": "THUMB_PENDING"})
		return
	}

	name := filepath.Base(video.ThumbPath)
	if name == "." || name == string(filepath.Separator) || name == "" {
		c.JSON(http.StatusNotFound, gin.H{"error": "缩略图不可用", "code": "THUMB_NOT_FOUND"})
		return
	}
	abs := filepath.Join(config.App.CacheDir, name)

	f, err := os.Open(abs)
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "缩略图不可用", "code": "THUMB_NOT_FOUND"})
		return
	}
	defer f.Close()

	info, err := f.Stat()
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "缩略图不可用", "code": "THUMB_NOT_FOUND"})
		return
	}

	c.Header("Content-Type", "image/jpeg")
	// 缩略图会随尺寸/质量升级重建，要求浏览器每次走条件请求（304 很轻）
	c.Header("Cache-Control", "private, no-cache")
	http.ServeContent(c.Writer, c.Request, name, info.ModTime(), f)
}
