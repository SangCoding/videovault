package handlers

import (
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

var streamContentTypes = map[string]string{
	".mp4":  "video/mp4",
	".m4v":  "video/mp4",
	".mkv":  "video/x-matroska",
	".webm": "video/webm",
	".mov":  "video/quicktime",
	".avi":  "video/x-msvideo",
	".ts":   "video/mp2t",
	".wmv":  "video/x-ms-wmv",
	".flv":  "video/x-flv",
}

// videoFilePath 通过「库根 + 相对路径」安全解析真实文件
func videoFilePath(video *models.Video) (string, os.FileInfo, error) {
	var library models.VideoLibrary
	if err := database.DB.First(&library, video.LibraryID).Error; err != nil {
		return "", nil, err
	}
	return utils.ResolveFile(library.Path, video.RelativePath)
}

// playbackAllowed 会话 Cookie 或流令牌任一通过即可
func playbackAllowed(c *gin.Context, videoID uint) bool {
	if s := sessions.Default(c); s != nil && s.Get("user_id") != nil {
		return true
	}
	token := c.Query("st")
	if token == "" {
		return false
	}
	claims, ok := VerifyStreamToken(token)
	if !ok {
		return false
	}
	return claims.VideoID == videoID
}

// StreamVideo 原始视频传输：支持 GET/HEAD、Range、206、416，不做转码。
func StreamVideo(c *gin.Context) {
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
		c.Header("WWW-Authenticate", "Session")
		c.JSON(http.StatusUnauthorized, gin.H{"error": "请先登录或使用播放授权", "code": "UNAUTHORIZED"})
		return
	}

	absPath, info, err := videoFilePath(&video)
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "视频文件不可访问", "code": "FILE_UNAVAILABLE"})
		return
	}

	f, err := os.Open(absPath)
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "视频文件不可访问", "code": "FILE_UNAVAILABLE"})
		return
	}
	defer f.Close()

	contentType := streamContentTypes[strings.ToLower(filepath.Ext(info.Name()))]
	if contentType == "" {
		contentType = "application/octet-stream"
	}

	c.Header("Content-Type", contentType)
	c.Header("X-Content-Type-Options", "nosniff")
	c.Header("Cache-Control", "private, no-store")

	// ServeContent 负责 Range/206/416/HEAD/Content-Length
	http.ServeContent(c.Writer, c.Request, info.Name(), info.ModTime(), f)
}
