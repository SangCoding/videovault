package handlers

import (
	"net/http"
	"strconv"
	"strings"
	"unicode/utf8"

	"hidevideo/backend/database"
	"hidevideo/backend/models"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

func normalizeTagName(raw string) (string, bool) {
	name := strings.TrimSpace(raw)
	if name == "" {
		return "", false
	}
	if utf8.RuneCountInString(name) > 50 {
		return "", false
	}
	return name, true
}

// GetTags 标签列表，附带视频数量
func GetTags(c *gin.Context) {
	var tags []models.Tag
	if err := database.DB.Order("sort_order ASC, name ASC").Find(&tags).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "获取标签失败", "code": "QUERY_FAILED"})
		return
	}

	type countRow struct {
		TagID uint
		Total int64
	}
	var rows []countRow
	database.DB.Model(&models.VideoTag{}).
		Select("tag_id, COUNT(*) AS total").
		Group("tag_id").Scan(&rows)
	counts := make(map[uint]int64, len(rows))
	for _, r := range rows {
		counts[r.TagID] = r.Total
	}

	result := make([]gin.H, 0, len(tags))
	for _, t := range tags {
		result = append(result, gin.H{
			"id":          t.ID,
			"name":        t.Name,
			"sort_order":  t.SortOrder,
			"video_count": counts[t.ID],
		})
	}
	c.JSON(http.StatusOK, result)
}

// AddTag 创建标签
func AddTag(c *gin.Context) {
	var req struct {
		Name string `json:"name" binding:"required"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "请输入标签名称", "code": "NAME_REQUIRED"})
		return
	}
	name, ok := normalizeTagName(req.Name)
	if !ok {
		c.JSON(http.StatusBadRequest, gin.H{"error": "标签名称需为 1-50 个字符", "code": "NAME_INVALID"})
		return
	}

	var count int64
	database.DB.Model(&models.Tag{}).Where("name = ?", name).Count(&count)
	if count > 0 {
		c.JSON(http.StatusConflict, gin.H{"error": "标签已存在", "code": "TAG_EXISTS"})
		return
	}

	tag := models.Tag{Name: name}
	if err := database.DB.Create(&tag).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "创建标签失败", "code": "CREATE_FAILED"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"id": tag.ID, "name": tag.Name, "video_count": 0})
}

// UpdateTag 修改标签名称
func UpdateTag(c *gin.Context) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 32)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "无效的标签 ID", "code": "BAD_TAG_ID"})
		return
	}
	var req struct {
		Name string `json:"name" binding:"required"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "请输入标签名称", "code": "NAME_REQUIRED"})
		return
	}
	name, ok := normalizeTagName(req.Name)
	if !ok {
		c.JSON(http.StatusBadRequest, gin.H{"error": "标签名称需为 1-50 个字符", "code": "NAME_INVALID"})
		return
	}

	var tag models.Tag
	if err := database.DB.First(&tag, id).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "标签不存在", "code": "TAG_NOT_FOUND"})
		return
	}

	var dupe int64
	database.DB.Model(&models.Tag{}).Where("name = ? AND id <> ?", name, id).Count(&dupe)
	if dupe > 0 {
		c.JSON(http.StatusConflict, gin.H{"error": "标签名称已存在", "code": "TAG_EXISTS"})
		return
	}

	if err := database.DB.Model(&tag).Update("name", name).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "更新标签失败", "code": "UPDATE_FAILED"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"id": tag.ID, "name": name})
}

// DeleteTag 删除标签及关联，不删除视频
func DeleteTag(c *gin.Context) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 32)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "无效的标签 ID", "code": "BAD_TAG_ID"})
		return
	}
	var tag models.Tag
	if err := database.DB.First(&tag, id).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "标签不存在", "code": "TAG_NOT_FOUND"})
		return
	}

	err = database.DB.Transaction(func(tx *gorm.DB) error {
		if err := tx.Where("tag_id = ?", tag.ID).Delete(&models.VideoTag{}).Error; err != nil {
			return err
		}
		return tx.Delete(&models.Tag{}, tag.ID).Error
	})
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "删除标签失败", "code": "DELETE_FAILED"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"message": "删除成功"})
}

// SetVideoTags 覆盖式设置视频标签
func SetVideoTags(c *gin.Context) {
	videoID, err := strconv.ParseUint(c.Param("id"), 10, 32)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "无效的视频 ID", "code": "BAD_VIDEO_ID"})
		return
	}
	var req struct {
		TagIDs []uint `json:"tag_ids"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "参数错误", "code": "BAD_REQUEST"})
		return
	}

	var video models.Video
	if err := database.DB.First(&video, videoID).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "视频不存在", "code": "VIDEO_NOT_FOUND"})
		return
	}

	seen := make(map[uint]bool, len(req.TagIDs))
	ids := make([]uint, 0, len(req.TagIDs))
	for _, id := range req.TagIDs {
		if id > 0 && !seen[id] {
			seen[id] = true
			ids = append(ids, id)
		}
	}

	var validTags []models.Tag
	if len(ids) > 0 {
		if err := database.DB.Where("id IN ?", ids).Find(&validTags).Error; err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "查询标签失败", "code": "QUERY_FAILED"})
			return
		}
		if len(validTags) != len(ids) {
			c.JSON(http.StatusBadRequest, gin.H{"error": "包含不存在的标签", "code": "TAG_NOT_FOUND"})
			return
		}
	}

	err = database.DB.Transaction(func(tx *gorm.DB) error {
		if err := tx.Where("video_id = ?", video.ID).Delete(&models.VideoTag{}).Error; err != nil {
			return err
		}
		for _, tag := range validTags {
			if err := tx.Create(&models.VideoTag{VideoID: video.ID, TagID: tag.ID}).Error; err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "更新标签失败", "code": "UPDATE_FAILED"})
		return
	}

	c.JSON(http.StatusOK, gin.H{"message": "已更新", "tag_ids": ids})
}

// AddVideoTag 为视频追加单个标签
func AddVideoTag(c *gin.Context) {
	videoID, err := strconv.ParseUint(c.Param("id"), 10, 32)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "无效的视频 ID", "code": "BAD_VIDEO_ID"})
		return
	}
	var req struct {
		TagID uint `json:"tag_id" binding:"required"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "请选择标签", "code": "TAG_REQUIRED"})
		return
	}

	var video models.Video
	if err := database.DB.First(&video, videoID).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "视频不存在", "code": "VIDEO_NOT_FOUND"})
		return
	}
	var tag models.Tag
	if err := database.DB.First(&tag, req.TagID).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "标签不存在", "code": "TAG_NOT_FOUND"})
		return
	}

	var count int64
	database.DB.Model(&models.VideoTag{}).
		Where("video_id = ? AND tag_id = ?", video.ID, tag.ID).Count(&count)
	if count > 0 {
		c.JSON(http.StatusOK, gin.H{"message": "标签已存在"})
		return
	}
	if err := database.DB.Create(&models.VideoTag{VideoID: video.ID, TagID: tag.ID}).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "添加标签失败", "code": "CREATE_FAILED"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"message": "添加成功"})
}

// RemoveVideoTag 移除视频标签
func RemoveVideoTag(c *gin.Context) {
	videoID, err := strconv.ParseUint(c.Param("id"), 10, 32)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "无效的视频 ID", "code": "BAD_VIDEO_ID"})
		return
	}
	tagID, err := strconv.ParseUint(c.Param("tagId"), 10, 32)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "无效的标签 ID", "code": "BAD_TAG_ID"})
		return
	}
	database.DB.Where("video_id = ? AND tag_id = ?", videoID, tagID).Delete(&models.VideoTag{})
	c.JSON(http.StatusOK, gin.H{"message": "已移除"})
}

// GetVideoTags 视频的标签
func GetVideoTags(c *gin.Context) {
	videoID, err := strconv.ParseUint(c.Param("id"), 10, 32)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "无效的视频 ID", "code": "BAD_VIDEO_ID"})
		return
	}
	var tags []models.Tag
	if err := database.DB.Joins("JOIN video_tags ON video_tags.tag_id = tags.id").
		Where("video_tags.video_id = ?", videoID).
		Order("tags.name ASC").
		Find(&tags).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "获取标签失败", "code": "QUERY_FAILED"})
		return
	}
	c.JSON(http.StatusOK, tags)
}
