package handlers

import (
	"net/http"
	"strconv"
	"strings"

	"hidevideo/backend/database"
	"hidevideo/backend/models"
	"hidevideo/backend/utils"

	"github.com/gin-gonic/gin"
)

// likeEscape 转义 LIKE 通配符，配合 ESCAPE '\' 使用
func likeEscape(s string) string {
	s = strings.ReplaceAll(s, `\`, `\\`)
	s = strings.ReplaceAll(s, `%`, `\%`)
	s = strings.ReplaceAll(s, `_`, `\_`)
	return s
}

// GetVideos 视频列表：支持库、目录（直接子项/递归）、标签、关键词、分页与排序。
func GetVideos(c *gin.Context) {
	page := 1
	pageSize := 48
	if v, err := strconv.Atoi(c.Query("page")); err == nil && v > 0 {
		page = v
	}
	if v, err := strconv.Atoi(c.Query("page_size")); err == nil && v > 0 {
		pageSize = v
	}
	if pageSize > 200 {
		pageSize = 200
	}

	query := database.DB.Model(&models.Video{}).Preload("Tags")

	if libID, err := strconv.ParseUint(c.Query("library_id"), 10, 32); err == nil && libID > 0 {
		query = query.Where("library_id = ?", uint(libID))
	}

	// 目录筛选：folder 参数存在即生效，空值表示库根
	if c.Query("folder") != "" || c.Query("folder_set") == "1" {
		folder, err := utils.CleanRel(c.Query("folder"))
		if err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "非法目录路径", "code": "BAD_PATH"})
			return
		}
		prefix := folder
		if prefix != "" {
			prefix += "/"
		}
		if c.Query("recursive") == "1" {
			query = query.Where(`relative_path LIKE ? ESCAPE '\'`, likeEscape(prefix)+"%")
		} else {
			query = query.Where(`relative_path LIKE ? ESCAPE '\' AND instr(substr(relative_path, ?), '/') = 0`,
				likeEscape(prefix)+"%", len(prefix)+1)
		}
	}

	if tagIDs := parseIDList(c.Query("tag_ids")); len(tagIDs) > 0 {
		sub := database.DB.Model(&models.VideoTag{}).
			Select("video_id").
			Where("tag_id IN ?", tagIDs).
			Group("video_id").
			Having("COUNT(DISTINCT tag_id) = ?", len(tagIDs))
		query = query.Where("id IN (?)", sub)
	}

	searchField := strings.TrimSpace(c.Query("field"))
	if searchField == "" {
		searchField = "name"
	}
	if keyword := strings.TrimSpace(c.Query("keyword")); keyword != "" {
		for _, kw := range strings.Fields(keyword) {
			pattern := "%" + likeEscape(kw) + "%"
			tagSub := database.DB.Model(&models.VideoTag{}).
				Select("video_id").
				Joins("JOIN tags ON tags.id = video_tags.tag_id").
				Where(`tags.name LIKE ? ESCAPE '\'`, pattern)
			switch searchField {
			case "tag":
				query = query.Where(`id IN (?)`, tagSub)
			case "all":
				query = query.Where(`(filename LIKE ? ESCAPE '\' OR id IN (?))`, pattern, tagSub)
			default:
				query = query.Where(`filename LIKE ? ESCAPE '\'`, pattern)
			}
		}
	}

	if c.Query("include_missing") != "1" {
		query = query.Where("status <> ?", "missing")
	}

	var total int64
	if err := query.Count(&total).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "查询视频失败", "code": "QUERY_FAILED"})
		return
	}

	orderBy := "created_at DESC"
	switch c.Query("sort") {
	case "name":
		orderBy = "filename ASC"
		if c.Query("order") == "desc" {
			orderBy = "filename DESC"
		}
	case "mtime":
		orderBy = "mtime DESC"
		if c.Query("order") == "asc" {
			orderBy = "mtime ASC"
		}
	case "duration":
		orderBy = "duration DESC"
		if c.Query("order") == "asc" {
			orderBy = "duration ASC"
		}
	case "size":
		orderBy = "size DESC"
		if c.Query("order") == "asc" {
			orderBy = "size ASC"
		}
	}

	var videos []models.Video
	if err := query.Order(orderBy).
		Offset((page - 1) * pageSize).
		Limit(pageSize).
		Find(&videos).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "查询视频失败", "code": "QUERY_FAILED"})
		return
	}
	if videos == nil {
		videos = []models.Video{}
	}

	totalPages := (int(total) + pageSize - 1) / pageSize
	c.JSON(http.StatusOK, gin.H{
		"list":        videos,
		"total":       total,
		"page":        page,
		"page_size":   pageSize,
		"total_pages": totalPages,
	})
}

// GetVideo 视频详情
func GetVideo(c *gin.Context) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 32)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "无效的视频 ID", "code": "BAD_VIDEO_ID"})
		return
	}
	var video models.Video
	if err := database.DB.Preload("Tags").First(&video, id).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "视频不存在", "code": "VIDEO_NOT_FOUND"})
		return
	}
	c.JSON(http.StatusOK, video)
}

func parseIDList(raw string) []uint {
	if raw == "" {
		return nil
	}
	var ids []uint
	for _, part := range strings.Split(raw, ",") {
		if n, err := strconv.ParseUint(strings.TrimSpace(part), 10, 32); err == nil && n > 0 {
			ids = append(ids, uint(n))
		}
	}
	return ids
}
