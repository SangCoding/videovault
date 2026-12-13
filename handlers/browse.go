package handlers

import (
	"io/fs"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strconv"
	"strings"

	"hidevideo/backend/database"
	"hidevideo/backend/models"
	"hidevideo/backend/utils"

	"github.com/gin-gonic/gin"
)

// FolderEntry 目录树节点
type FolderEntry struct {
	Name        string `json:"name"`
	Path        string `json:"path"`
	HasChildren bool   `json:"has_children"`
	VideoCount  int64  `json:"video_count"`
}

// Breadcrumb 面包屑
type Breadcrumb struct {
	Name string `json:"name"`
	Path string `json:"path"`
}

func listRecursiveFolders(root string, libID uint, keywords []string) []FolderEntry {
	var videos []models.Video
	database.DB.Select("relative_path").Where("library_id = ?", libID).Find(&videos)

	// 统计每个目录（含子目录）的视频数：为每条视频的所有上级目录累加
	counts := make(map[string]int64)
	for _, v := range videos {
		dir := path.Dir(v.RelativePath)
		for dir != "." && dir != "/" && dir != "" {
			counts[dir]++
			next := path.Dir(dir)
			if next == "." || next == dir {
				break
			}
			dir = next
		}
	}

	folders := make([]FolderEntry, 0, 64)
	_ = filepath.WalkDir(root, func(p string, entry fs.DirEntry, err error) error {
		if err != nil || p == root {
			return nil
		}
		if entry.Type()&os.ModeSymlink != 0 {
			if entry.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		if !entry.IsDir() {
			return nil
		}
		relPath, relErr := filepath.Rel(root, p)
		if relErr != nil {
			return nil
		}
		relPath = filepath.ToSlash(relPath)
		if len(keywords) > 0 {
			haystack := strings.ToLower(relPath)
			matched := true
			for _, kw := range keywords {
				if !strings.Contains(haystack, kw) {
					matched = false
					break
				}
			}
			if !matched {
				return nil
			}
		}
		folders = append(folders, FolderEntry{
			Name:       entry.Name(),
			Path:       relPath,
			VideoCount: counts[relPath],
		})
		if len(folders) >= 5000 {
			return fs.SkipAll
		}
		return nil
	})

	sort.Slice(folders, func(i, j int) bool {
		return strings.ToLower(folders[i].Path) < strings.ToLower(folders[j].Path)
	})
	return folders
}

func buildBreadcrumbs(libraryName, rel string) []Breadcrumb {
	items := []Breadcrumb{{Name: libraryName, Path: ""}}
	cur := ""
	for _, seg := range strings.Split(rel, "/") {
		if seg == "" {
			continue
		}
		if cur == "" {
			cur = seg
		} else {
			cur = cur + "/" + seg
		}
		items = append(items, Breadcrumb{Name: seg, Path: cur})
	}
	return items
}

// GetLibraryFolders 实时读取库内目录，按需返回直接子目录。
func GetLibraryFolders(c *gin.Context) {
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
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "非法路径", "code": "BAD_PATH"})
		return
	}

	absDir, err := utils.Resolve(library.Path, rel)
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "目录不存在或不可访问", "code": "FOLDER_NOT_FOUND"})
		return
	}
	info, err := os.Stat(absDir)
	if err != nil || !info.IsDir() {
		c.JSON(http.StatusNotFound, gin.H{"error": "目录不存在", "code": "FOLDER_NOT_FOUND"})
		return
	}

	entries, err := os.ReadDir(absDir)
	if err != nil {
		c.JSON(http.StatusForbidden, gin.H{"error": "目录不可读", "code": "FOLDER_UNREADABLE"})
		return
	}

	// 目录名模糊搜索：多个关键词用空格分隔，需全部命中（不区分大小写）
	keywords := strings.Fields(strings.ToLower(strings.TrimSpace(c.Query("keyword"))))

	// recursive=1：返回根目录下的所有层级目录（右侧“全部目录”视图）
	if c.Query("recursive") == "1" {
		folders := listRecursiveFolders(library.Path, library.ID, keywords)
		parent := ""
		if rel != "" {
			parent = path.Dir(rel)
			if parent == "." {
				parent = ""
			}
		}
		c.JSON(http.StatusOK, gin.H{
			"library":     gin.H{"id": library.ID, "name": library.Name},
			"path":        rel,
			"parent":      parent,
			"breadcrumbs": buildBreadcrumbs(library.Name, rel),
			"folders":     folders,
			"exists":      true,
		})
		return
	}

	folders := make([]FolderEntry, 0, len(entries))
	for _, entry := range entries {
		if entry.Type()&os.ModeSymlink != 0 || !entry.IsDir() {
			continue
		}
		nameMatched := true
		for _, kw := range keywords {
			if !strings.Contains(strings.ToLower(entry.Name()), kw) {
				nameMatched = false
				break
			}
		}
		if !nameMatched {
			continue
		}
		childRel := entry.Name()
		if rel != "" {
			childRel = rel + "/" + entry.Name()
		}
		hasChildren := false
		if sub, subErr := os.ReadDir(filepath.Join(absDir, entry.Name())); subErr == nil {
			for _, s := range sub {
				if s.IsDir() && s.Type()&os.ModeSymlink == 0 {
					hasChildren = true
					break
				}
			}
		}
		// 统计该目录（含子目录）下的视频数量，直接使用索引数据，避免每次遍历文件系统
		var videoCount int64
		prefix := likeEscape(childRel+"/") + "%"
		database.DB.Model(&models.Video{}).
			Where("library_id = ? AND relative_path LIKE ? ESCAPE '\\'", libID, prefix).
			Count(&videoCount)

		folders = append(folders, FolderEntry{
			Name:        entry.Name(),
			Path:        childRel,
			HasChildren: hasChildren,
			VideoCount:  videoCount,
		})
	}

	sort.Slice(folders, func(i, j int) bool {
		return strings.ToLower(folders[i].Name) < strings.ToLower(folders[j].Name)
	})

	parent := ""
	if rel != "" {
		parent = path.Dir(rel)
		if parent == "." {
			parent = ""
		}
	}

	c.JSON(http.StatusOK, gin.H{
		"library":     gin.H{"id": library.ID, "name": library.Name},
		"path":        rel,
		"parent":      parent,
		"breadcrumbs": buildBreadcrumbs(library.Name, rel),
		"folders":     folders,
		"exists":      true,
	})
}
