package main

import (
	"log"
	"net/http"
	"strings"

	"hidevideo/backend/config"
	"hidevideo/backend/database"
	"hidevideo/backend/handlers"
	"hidevideo/backend/utils"

	"github.com/gin-contrib/sessions"
	"github.com/gin-contrib/sessions/cookie"
	"github.com/gin-gonic/gin"
)

func main() {
	if err := database.Init(); err != nil {
		panic(err)
	}
	utils.InitThumbnailQueue()

	gin.SetMode(gin.ReleaseMode)
	r := gin.Default()

	store := cookie.NewStore([]byte(config.SessionConfig.Secret))
	store.Options(sessions.Options{
		Path:     "/",
		MaxAge:   config.SessionConfig.MaxAge,
		HttpOnly: true,
		Secure:   config.App.SessionSecure,
		SameSite: http.SameSiteLaxMode,
	})
	r.Use(sessions.Sessions("hidevideo_session", store))
	r.Use(handlers.SameOriginGuard())

	api := r.Group("/api")
	{
		api.GET("/healthz", healthz)
		api.POST("/play/exchange", handlers.ExchangePlayTicket)
		// 播放传输自行校验会话或流令牌，不能放在登录中间件之后
		api.GET("/videos/:id/stream", handlers.StreamVideo)
		api.HEAD("/videos/:id/stream", handlers.StreamVideo)

		auth := api.Group("/auth")
		{
			auth.POST("/login", handlers.Login)
			auth.POST("/logout", handlers.Logout)
			auth.GET("/check", handlers.CheckAuth)
		}

		protected := api.Group("")
		protected.Use(handlers.AuthMiddleware())
		{
			libraries := protected.Group("/libraries")
			{
				libraries.GET("", handlers.GetLibraries)
				libraries.POST("", handlers.RequireAdmin(), handlers.AddLibrary)
				libraries.GET("/:id/folders", handlers.GetLibraryFolders)
				libraries.DELETE("/:id/folders", handlers.RequireAdmin(), handlers.DeleteFolder)
				libraries.PATCH("/:id/folders", handlers.RequireAdmin(), handlers.RenameFolder)
				libraries.GET("/:id/scan", handlers.GetScanStatus)
				libraries.POST("/:id/scan", handlers.RequireAdmin(), handlers.ScanLibrary)
			}

			videos := protected.Group("/videos")
			{
				videos.GET("", handlers.GetVideos)
				videos.GET("/:id", handlers.GetVideo)
				videos.GET("/:id/thumbnail", handlers.GetThumbnail)
				videos.POST("/:id/play-ticket", handlers.IssuePlayTicket)

				videos.GET("/:id/tags", handlers.GetVideoTags)
				videos.PUT("/:id/tags", handlers.SetVideoTags)
				videos.POST("/:id/tags", handlers.AddVideoTag)
				videos.DELETE("/:id/tags/:tagId", handlers.RemoveVideoTag)

				videos.POST("/move", handlers.RequireAdmin(), handlers.MoveVideos)
				videos.DELETE("/:id", handlers.RequireAdmin(), handlers.DeleteVideo)
			}

			tags := protected.Group("/tags")
			{
				tags.GET("", handlers.GetTags)
				tags.POST("", handlers.AddTag)
				tags.PUT("/:id", handlers.UpdateTag)
				tags.PATCH("/:id", handlers.UpdateTag)
				tags.DELETE("/:id", handlers.DeleteTag)
			}

			protected.GET("/users/me", handlers.GetCurrentUser)
			protected.PUT("/users/password", handlers.UpdateUserPassword)
		}
	}

	serveFrontend(r)

	addr := ":" + config.App.Port
	log.Printf("[server] 影仓已启动，监听 %s", addr)
	if err := r.Run(addr); err != nil {
		log.Fatalf("[server] 启动失败: %v", err)
	}
}

func healthz(c *gin.Context) {
	dbOK := false
	if sqlDB, err := database.DB.DB(); err == nil && sqlDB.Ping() == nil {
		dbOK = true
	}
	status := http.StatusOK
	if !dbOK {
		status = http.StatusServiceUnavailable
	}
	c.JSON(status, gin.H{
		"status":  map[bool]string{true: "ok", false: "degraded"}[dbOK],
		"db":      dbOK,
		"ffmpeg":  utils.HasFFmpeg(),
		"ffprobe": utils.HasFFprobe(),
		"version": "1.0.14-dev",
	})
}

// serveFrontend 托管 Vue 构建产物；/api 前缀未命中时返回 JSON 404。
func serveFrontend(r *gin.Engine) {
	distDir := http.Dir("./frontend/dist")
	fileServer := http.FileServer(distDir)

	r.NoRoute(func(c *gin.Context) {
		p := c.Request.URL.Path
		if strings.HasPrefix(p, "/api/") {
			c.JSON(http.StatusNotFound, gin.H{"error": "接口不存在", "code": "NOT_FOUND"})
			return
		}
		if p != "/" {
			if f, err := distDir.Open(p); err == nil {
				_ = f.Close()
				fileServer.ServeHTTP(c.Writer, c.Request)
				return
			}
		}
		c.File("./frontend/dist/index.html")
	})
}
