package database

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"log"
	"path/filepath"
	"strings"

	"hidevideo/backend/config"
	"hidevideo/backend/models"

	"golang.org/x/crypto/bcrypt"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

var DB *gorm.DB

// Init 初始化数据库：连接、迁移、索引、按配置同步视频库、初始化管理员。
func Init() error {
	var err error
	dsn := fmt.Sprintf("%s?_busy_timeout=5000&_journal_mode=WAL&_synchronous=NORMAL", config.DatabaseConfig.Path)
	DB, err = gorm.Open(sqlite.Open(dsn), &gorm.Config{
		Logger: logger.Default.LogMode(logger.Warn),
	})
	if err != nil {
		return err
	}

	prepareForMigration()

	modelsToMigrate := []interface{}{
		&models.User{},
		&models.VideoLibrary{},
		&models.Video{},
		&models.Tag{},
		&models.Comment{},
		&models.VideoTag{},
		&models.Actor{},
		&models.VideoActor{},
		&models.Folder{},
		&models.ScanJob{},
		&models.PlayTicket{},
	}
	for _, m := range modelsToMigrate {
		if err := DB.AutoMigrate(m); err != nil {
			return fmt.Errorf("automigrate %T: %w", m, err)
		}
	}

	if err := migrateLegacyVideos(); err != nil {
		log.Printf("[database] 旧数据迁移警告: %v", err)
	}
	createIndexes()
	createDefaultUser()

	return nil
}

// migrateLegacyVideos 为历史记录回填 relative_path（不删除、不清库）
func migrateLegacyVideos() error {
	var videos []models.Video
	if err := DB.Where("relative_path = '' OR relative_path IS NULL").Find(&videos).Error; err != nil {
		return err
	}
	if len(videos) == 0 {
		return nil
	}

	libCache := map[uint]string{}
	for _, v := range videos {
		libPath, ok := libCache[v.LibraryID]
		if !ok {
			var lib models.VideoLibrary
			if err := DB.First(&lib, v.LibraryID).Error; err != nil {
				continue
			}
			libPath = lib.Path
			libCache[v.LibraryID] = libPath
		}
		rel, err := filepath.Rel(libPath, v.Filepath)
		if err != nil || strings.HasPrefix(rel, "..") {
			DB.Model(&models.Video{}).Where("id = ?", v.ID).Updates(map[string]interface{}{
				"status":        "probe_error",
				"status_detail": "历史路径无法映射到当前库根目录，请重新扫描",
			})
			continue
		}
		DB.Model(&models.Video{}).Where("id = ?", v.ID).Updates(map[string]interface{}{
			"relative_path": filepath.ToSlash(rel),
			"filename":      filepath.Base(v.Filepath),
			"thumb_status":  "pending",
		})
	}
	log.Printf("[database] 已回填 %d 条历史记录的相对路径", len(videos))
	return nil
}

// prepareForMigration 处理历史版本的索引 DDL。
// gorm sqlite 驱动解析 sqlite_master 时要求 CREATE INDEX 单行，
// 早期版本写入的多行索引会触发 "invalid DDL"，这里先删除再重建。
func prepareForMigration() {
	var ddl string
	err := DB.Raw(`SELECT sql FROM sqlite_master WHERE type = 'index' AND name = 'idx_videos_lib_relpath'`).
		Scan(&ddl).Error
	if err != nil || ddl == "" {
		return
	}
	if strings.ContainsAny(ddl, "\r\n") {
		if err := DB.Exec(`DROP INDEX IF EXISTS idx_videos_lib_relpath`).Error; err != nil {
			log.Printf("[database] 重建索引失败: %v", err)
		}
	}
}

func createIndexes() {
	stmts := []string{
		// 单行语句：驱动会解析 sqlite_master 中的索引定义
		`CREATE UNIQUE INDEX IF NOT EXISTS idx_videos_lib_relpath ON videos(library_id, relative_path) WHERE relative_path <> ''`,
		`CREATE INDEX IF NOT EXISTS idx_videos_lib_status ON videos(library_id, status)`,
	}
	for _, stmt := range stmts {
		if err := DB.Exec(stmt).Error; err != nil {
			log.Printf("[database] 创建索引失败: %v (%s)", err, stmt)
		}
	}
}

func randomPassword() string {
	buf := make([]byte, 9)
	if _, err := rand.Read(buf); err != nil {
		return "ChangeMe-Now"
	}
	return hex.EncodeToString(buf)
}

// createDefaultUser 首次启动创建管理员，口令来自环境变量或随机生成。
func createDefaultUser() {
	var count int64
	DB.Model(&models.User{}).Count(&count)
	if count > 0 {
		return
	}
	password := config.App.AdminInitPassword
	generated := false
	if password == "" {
		password = randomPassword()
		generated = true
	}
	hashed, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		log.Printf("[database] 初始化管理员失败: %v", err)
		return
	}
	user := models.User{
		Username: "admin",
		Password: string(hashed),
		Role:     "admin",
	}
	if err := DB.Create(&user).Error; err != nil {
		log.Printf("[database] 创建管理员失败: %v", err)
		return
	}
	if generated {
		log.Printf("[database] 已创建管理员 admin，初始口令（仅显示一次）: %s", password)
	} else {
		log.Printf("[database] 已创建管理员 admin，口令取自 ADMIN_INIT_PASSWORD")
	}
}

// GetDB 获取数据库实例
func GetDB() *gorm.DB {
	return DB
}
