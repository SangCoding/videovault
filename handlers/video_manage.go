package handlers

import (
	"fmt"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"strconv"
	"strings"

	"hidevideo/backend/config"
	"hidevideo/backend/database"
	"hidevideo/backend/models"
	"hidevideo/backend/utils"

	"github.com/gin-gonic/gin"
)

// DeleteVideo 删除单个视频文件及其索引（仅管理员）。
func DeleteVideo(c *gin.Context) {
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

	var library models.VideoLibrary
	if err := database.DB.First(&library, video.LibraryID).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "视频库不存在", "code": "LIBRARY_NOT_FOUND"})
		return
	}

	absPath, info, err := utils.ResolveFile(library.Path, video.RelativePath)
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "文件不存在或不可访问", "code": "VIDEO_NOT_FOUND"})
		return
	}
	if info.IsDir() {
		c.JSON(http.StatusBadRequest, gin.H{"error": "目标不是文件", "code": "BAD_REQUEST"})
		return
	}

	if err := os.Remove(absPath); err != nil {
		message := "删除文件失败: " + err.Error()
		if isReadOnlyError(err) {
			message = "视频目录为只读挂载，无法删除；请以可写方式挂载视频目录后重试"
		}
		c.JSON(http.StatusInternalServerError, gin.H{"error": message, "code": "DELETE_FAILED"})
		return
	}

	database.DB.Where("video_id = ?", video.ID).Delete(&models.VideoTag{})
	database.DB.Unscoped().Delete(&models.Video{ID: video.ID})

	// 清理缩略图缓存
	if matches, globErr := filepath.Glob(filepath.Join(config.App.CacheDir, fmt.Sprintf("thumb_%d_*.jpg", video.ID))); globErr == nil {
		for _, match := range matches {
			_ = os.Remove(match)
		}
	}

	c.JSON(http.StatusOK, gin.H{"deleted": video.ID})
}

// MoveVideos 将多个视频移动到同一库内的目标目录（仅管理员）。
func MoveVideos(c *gin.Context) {
	var req struct {
		IDs    []uint `json:"ids" binding:"required"`
		Target string `json:"target"`
	}
	if err := c.ShouldBindJSON(&req); err != nil || len(req.IDs) == 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "请选择要移动的视频", "code": "BAD_REQUEST"})
		return
	}

	targetRel, err := utils.CleanRel(req.Target)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "目标目录非法", "code": "BAD_PATH"})
		return
	}

	var videos []models.Video
	if err := database.DB.Where("id IN ?", req.IDs).Find(&videos).Error; err != nil || len(videos) == 0 {
		c.JSON(http.StatusNotFound, gin.H{"error": "视频不存在", "code": "VIDEO_NOT_FOUND"})
		return
	}

	libID := videos[0].LibraryID
	for _, v := range videos {
		if v.LibraryID != libID {
			c.JSON(http.StatusBadRequest, gin.H{"error": "只能在同一视频库内移动", "code": "BAD_REQUEST"})
			return
		}
	}

	var library models.VideoLibrary
	if err := database.DB.First(&library, libID).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "视频库不存在", "code": "LIBRARY_NOT_FOUND"})
		return
	}

	targetAbs, err := utils.Resolve(library.Path, targetRel)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "目标目录非法", "code": "BAD_PATH"})
		return
	}
	info, err := os.Stat(targetAbs)
	if err != nil || !info.IsDir() {
		c.JSON(http.StatusNotFound, gin.H{"error": "目标目录不存在", "code": "FOLDER_NOT_FOUND"})
		return
	}

	type moveItem struct {
		video  models.Video
		src    string
		dest   string
		newRel string
	}

	items := make([]moveItem, 0, len(videos))
	for _, v := range videos {
		src, srcInfo, err := utils.ResolveFile(library.Path, v.RelativePath)
		if err != nil || srcInfo.IsDir() {
			c.JSON(http.StatusNotFound, gin.H{"error": "文件不存在: " + v.RelativePath, "code": "VIDEO_NOT_FOUND"})
			return
		}
		dest := filepath.Join(targetAbs, filepath.Base(v.RelativePath))
		if dest == src {
			continue
		}
		if _, statErr := os.Stat(dest); statErr == nil {
			c.JSON(http.StatusConflict, gin.H{"error": "目标目录已有同名文件: " + filepath.Base(v.RelativePath), "code": "MOVE_EXISTS"})
			return
		}
		newRel := filepath.Base(v.RelativePath)
		if targetRel != "" {
			newRel = filepath.ToSlash(filepath.Join(targetRel, newRel))
		}
		items = append(items, moveItem{video: v, src: src, dest: dest, newRel: newRel})
	}

	moved := 0
	for _, item := range items {
		if err := os.Rename(item.src, item.dest); err != nil {
			message := "移动失败: " + err.Error()
			if isReadOnlyError(err) {
				message = "视频目录为只读挂载，无法移动；请以可写方式挂载视频目录后重试"
			}
			c.JSON(http.StatusInternalServerError, gin.H{
				"error": message,
				"code":  "MOVE_FAILED",
				"moved": moved,
			})
			return
		}
		database.DB.Model(&models.Video{}).Where("id = ?", item.video.ID).Updates(map[string]interface{}{
			"relative_path": item.newRel,
			"filepath":      item.dest,
		})
		moved++
	}

	c.JSON(http.StatusOK, gin.H{"moved": moved})
}

func isReadOnlyError(err error) bool {
	msg := strings.ToLower(err.Error())
	return strings.Contains(msg, "read-only") || strings.Contains(msg, "permission denied")
}

// DeleteFolder 删除目录及其下所有视频索引与文件（仅管理员）。
func DeleteFolder(c *gin.Context) {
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

	rel, err := utils.CleanRel(c.Query("path"))
	if err != nil || rel == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "不能删除视频库根目录", "code": "BAD_PATH"})
		return
	}

	absPath, err := utils.Resolve(library.Path, rel)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "目录非法", "code": "BAD_PATH"})
		return
	}
	info, err := os.Stat(absPath)
	if err != nil || !info.IsDir() {
		c.JSON(http.StatusNotFound, gin.H{"error": "目录不存在", "code": "FOLDER_NOT_FOUND"})
		return
	}

	var videos []models.Video
	prefix := likeEscape(rel+"/") + "%"
	database.DB.Select("id").Where("library_id = ? AND relative_path LIKE ? ESCAPE '\\'", libID, prefix).Find(&videos)

	if err := os.RemoveAll(absPath); err != nil {
		message := "删除目录失败: " + err.Error()
		if isReadOnlyError(err) {
			message = "视频目录为只读挂载，无法删除；请以可写方式挂载视频目录后重试"
		}
		c.JSON(http.StatusInternalServerError, gin.H{"error": message, "code": "FOLDER_DELETE_FAILED"})
		return
	}

	if len(videos) > 0 {
		ids := make([]uint, 0, len(videos))
		for _, v := range videos {
			ids = append(ids, v.ID)
			if matches, globErr := filepath.Glob(filepath.Join(config.App.CacheDir, fmt.Sprintf("thumb_%d_*.jpg", v.ID))); globErr == nil {
				for _, match := range matches {
					_ = os.Remove(match)
				}
			}
		}
		for i := 0; i < len(ids); i += 500 {
			end := i + 500
			if end > len(ids) {
				end = len(ids)
			}
			chunk := ids[i:end]
			database.DB.Where("video_id IN ?", chunk).Delete(&models.VideoTag{})
			database.DB.Unscoped().Delete(&models.Video{}, chunk)
		}
	}

	c.JSON(http.StatusOK, gin.H{"deleted": rel, "videos": len(videos)})
}

// RenameFolder 重命名目录，并同步其下视频的相对路径（仅管理员）。
func RenameFolder(c *gin.Context) {
	libID, err := strconv.ParseUint(c.Param("id"), 10, 32)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "无效的视频库 ID", "code": "BAD_LIBRARY_ID"})
		return
	}
	var req struct {
		Path string `json:"path" binding:"required"`
		Name string `json:"name" binding:"required"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "请输入目录名", "code": "BAD_REQUEST"})
		return
	}

	var library models.VideoLibrary
	if err := database.DB.First(&library, libID).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "视频库不存在", "code": "LIBRARY_NOT_FOUND"})
		return
	}

	rel, err := utils.CleanRel(req.Path)
	if err != nil || rel == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "不能重命名视频库根目录", "code": "BAD_PATH"})
		return
	}

	name := strings.TrimSpace(req.Name)
	if name == "" || name == "." || name == ".." || len(name) > 200 ||
		strings.ContainsAny(name, `/\`) || strings.ContainsRune(name, 0) {
		c.JSON(http.StatusBadRequest, gin.H{"error": "目录名不合法", "code": "BAD_FOLDER_NAME"})
		return
	}

	srcAbs, err := utils.Resolve(library.Path, rel)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "目录非法", "code": "BAD_PATH"})
		return
	}
	info, err := os.Stat(srcAbs)
	if err != nil || !info.IsDir() {
		c.JSON(http.StatusNotFound, gin.H{"error": "目录不存在", "code": "FOLDER_NOT_FOUND"})
		return
	}

	parentRel := path.Dir(rel)
	if parentRel == "." {
		parentRel = ""
	}
	newRel := name
	if parentRel != "" {
		newRel = parentRel + "/" + name
	}
	if newRel == rel {
		c.JSON(http.StatusBadRequest, gin.H{"error": "新目录名与当前相同", "code": "BAD_FOLDER_NAME"})
		return
	}

	parentAbs, err := utils.Resolve(library.Path, parentRel)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "父目录非法", "code": "BAD_PATH"})
		return
	}
	destAbs := filepath.Join(parentAbs, name)
	if _, statErr := os.Stat(destAbs); statErr == nil {
		c.JSON(http.StatusConflict, gin.H{"error": "目标目录已存在", "code": "FOLDER_EXISTS"})
		return
	}

	if err := os.Rename(srcAbs, destAbs); err != nil {
		message := "重命名失败: " + err.Error()
		if isReadOnlyError(err) {
			message = "视频目录为只读挂载，无法重命名；请以可写方式挂载视频目录后重试"
		}
		c.JSON(http.StatusInternalServerError, gin.H{"error": message, "code": "FOLDER_RENAME_FAILED"})
		return
	}

	var videos []models.Video
	prefix := likeEscape(rel+"/") + "%"
	database.DB.Select("id", "relative_path").
		Where("library_id = ? AND relative_path LIKE ? ESCAPE '\\'", libID, prefix).
		Find(&videos)
	for _, v := range videos {
		suffix := strings.TrimPrefix(v.RelativePath, rel)
		newVideoRel := newRel + suffix
		newVideoAbs := filepath.Join(destAbs, filepath.FromSlash(strings.TrimPrefix(suffix, "/")))
		database.DB.Model(&models.Video{}).Where("id = ?", v.ID).Updates(map[string]interface{}{
			"relative_path": newVideoRel,
			"filepath":      newVideoAbs,
		})
	}

	c.JSON(http.StatusOK, gin.H{"path": newRel, "name": name, "videos": len(videos)})
}
