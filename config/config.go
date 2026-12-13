package config

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"
)

// App 应用级配置，全部来自环境变量
var (
	App = struct {
		Port              string
		DataDir           string
		CacheDir          string
		BaseURL           string
		SessionSecret     string
		TicketSecret      string
		SessionSecure     bool
		AdminInitPassword string
		ThumbConcurrency  int
		ThumbTimeout      time.Duration
		ThumbWidth        int
		ThumbHeight       int
		VideoExtensions   []string
	}{
		Port:             "8080",
		DataDir:          "./data",
		CacheDir:         "./cache/thumbnails",
		ThumbConcurrency: 2,
		ThumbTimeout:     30 * time.Second,
		ThumbWidth:       640,
		ThumbHeight:      360,
		VideoExtensions:  []string{".mp4", ".mkv", ".mov", ".avi", ".ts", ".m4v", ".webm", ".wmv", ".flv"},
	}

	// ServerConfig 兼容上游代码的服务器配置视图
	ServerConfig = struct {
		Port       string
		StaticPath string
		UploadPath string
	}{}

	// DatabaseConfig 数据库配置
	DatabaseConfig = struct {
		Path string
	}{}

	// SessionConfig Session 配置
	SessionConfig = struct {
		Secret string
		MaxAge int
	}{}
)

// LoginProtectionConfig 登录保护配置（沿用上游实现）
var LoginProtectionConfig = struct {
	Enabled     bool
	MaxAttempts int
	LockoutTime time.Duration
	mu          sync.RWMutex
}{
	Enabled:     true,
	MaxAttempts: 5,
	LockoutTime: 10 * time.Minute,
}

// GetLoginProtectionEnabled 获取登录保护是否开启
func GetLoginProtectionEnabled() bool {
	LoginProtectionConfig.mu.RLock()
	defer LoginProtectionConfig.mu.RUnlock()
	return LoginProtectionConfig.Enabled
}

// SetLoginProtectionEnabled 设置登录保护是否开启
func SetLoginProtectionEnabled(enabled bool) {
	LoginProtectionConfig.mu.Lock()
	defer LoginProtectionConfig.mu.Unlock()
	LoginProtectionConfig.Enabled = enabled
}

// GetMaxAttempts 获取最大登录尝试次数
func GetMaxAttempts() int {
	LoginProtectionConfig.mu.RLock()
	defer LoginProtectionConfig.mu.RUnlock()
	return LoginProtectionConfig.MaxAttempts
}

// GetLockoutTime 获取锁定时间
func GetLockoutTime() time.Duration {
	LoginProtectionConfig.mu.RLock()
	defer LoginProtectionConfig.mu.RUnlock()
	return LoginProtectionConfig.LockoutTime
}

func env(key, def string) string {
	if v := strings.TrimSpace(os.Getenv(key)); v != "" {
		return v
	}
	return def
}

func envInt(key string, def int) int {
	if v := strings.TrimSpace(os.Getenv(key)); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n > 0 {
			return n
		}
	}
	return def
}

func envBool(key string, def bool) bool {
	if v := strings.TrimSpace(os.Getenv(key)); v != "" {
		if b, err := strconv.ParseBool(v); err == nil {
			return b
		}
	}
	return def
}

// secretFromEnvOrFile 读取密钥：优先环境变量，否则读取/生成数据目录下的密钥文件
func secretFromEnvOrFile(envKey, fileName string) string {
	if v := strings.TrimSpace(os.Getenv(envKey)); v != "" {
		return v
	}
	path := filepath.Join(App.DataDir, fileName)
	if b, err := os.ReadFile(path); err == nil && len(strings.TrimSpace(string(b))) >= 16 {
		return strings.TrimSpace(string(b))
	}
	buf := make([]byte, 32)
	if _, err := rand.Read(buf); err != nil {
		panic(fmt.Sprintf("生成 %s 失败: %v", envKey, err))
	}
	secret := hex.EncodeToString(buf)
	if err := os.MkdirAll(App.DataDir, 0o755); err != nil {
		panic(err)
	}
	if err := os.WriteFile(path, []byte(secret), 0o600); err != nil {
		panic(err)
	}
	log.Printf("[config] 已生成新的 %s 并写入 %s", envKey, path)
	return secret
}

func init() {
	App.Port = env("APP_PORT", "8080")
	App.DataDir = env("DATA_DIR", "./data")
	App.CacheDir = env("CACHE_DIR", "./cache/thumbnails")
	App.BaseURL = strings.TrimRight(env("APP_BASE_URL", ""), "/")
	App.SessionSecure = envBool("SESSION_SECURE", false)
	App.AdminInitPassword = strings.TrimSpace(os.Getenv("ADMIN_INIT_PASSWORD"))
	App.ThumbConcurrency = envInt("THUMB_CONCURRENCY", 2)
	App.ThumbTimeout = time.Duration(envInt("THUMB_TIMEOUT_SECONDS", 30)) * time.Second
	App.ThumbWidth = envInt("THUMB_WIDTH", 640)
	App.ThumbHeight = envInt("THUMB_HEIGHT", 360)

	ServerConfig.Port = App.Port
	ServerConfig.StaticPath = App.CacheDir
	ServerConfig.UploadPath = App.DataDir

	DatabaseConfig.Path = filepath.Join(App.DataDir, "hidevideo.db")
	SessionConfig.Secret = secretFromEnvOrFile("SESSION_SECRET", "session.secret")
	SessionConfig.MaxAge = 86400 * 7
	App.TicketSecret = secretFromEnvOrFile("TICKET_SECRET", "ticket.secret")

	for _, dir := range []string{App.DataDir, App.CacheDir, "./logs"} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			log.Printf("[config] 创建目录失败 %s: %v", dir, err)
		}
	}

	log.Printf("[config] 视频库由管理员在「影仓」界面添加根目录，无需环境变量")
}
