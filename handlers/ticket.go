package handlers

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"hidevideo/backend/config"
	"hidevideo/backend/database"
	"hidevideo/backend/models"

	"github.com/gin-gonic/gin"
)

const (
	ticketTTL      = 10 * time.Minute
	streamTokenTTL = 4 * time.Hour
)

type streamClaims struct {
	VideoID uint   `json:"v"`
	Exp     int64  `json:"exp"`
	Nonce   string `json:"n"`
}

func hashTicket(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}

func signPayload(payload []byte) string {
	mac := hmac.New(sha256.New, []byte(config.App.TicketSecret))
	mac.Write(payload)
	return hex.EncodeToString(mac.Sum(nil))
}

// makeStreamToken 生成可多次使用的播放令牌
func makeStreamToken(videoID uint) string {
	nonce := make([]byte, 12)
	_, _ = rand.Read(nonce)
	claims := streamClaims{
		VideoID: videoID,
		Exp:     time.Now().Add(streamTokenTTL).Unix(),
		Nonce:   hex.EncodeToString(nonce),
	}
	raw, _ := json.Marshal(claims)
	body := base64.RawURLEncoding.EncodeToString(raw)
	return body + "." + signPayload([]byte(body))
}

// VerifyStreamToken 校验播放令牌
func VerifyStreamToken(token string) (streamClaims, bool) {
	parts := strings.Split(token, ".")
	if len(parts) != 2 {
		return streamClaims{}, false
	}
	expected := signPayload([]byte(parts[0]))
	if !hmac.Equal([]byte(expected), []byte(parts[1])) {
		return streamClaims{}, false
	}
	raw, err := base64.RawURLEncoding.DecodeString(parts[0])
	if err != nil {
		return streamClaims{}, false
	}
	var claims streamClaims
	if err := json.Unmarshal(raw, &claims); err != nil {
		return streamClaims{}, false
	}
	if time.Now().Unix() > claims.Exp {
		return streamClaims{}, false
	}
	return claims, true
}

// IssuePlayTicket 已登录用户为某个视频申请一次性票据
func IssuePlayTicket(c *gin.Context) {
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

	buf := make([]byte, 24)
	if _, err := rand.Read(buf); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "票据生成失败", "code": "TICKET_GEN_FAILED"})
		return
	}
	token := hex.EncodeToString(buf)

	userID := uint(0)
	if v, ok := c.Get("user_id"); ok {
		if n, ok := v.(uint); ok {
			userID = n
		}
	}

	ticket := models.PlayTicket{
		TicketHash: hashTicket(token),
		VideoID:    video.ID,
		UserID:     userID,
		ExpiresAt:  time.Now().Add(ticketTTL),
	}
	if err := database.DB.Create(&ticket).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "票据保存失败", "code": "TICKET_SAVE_FAILED"})
		return
	}

	// 顺手清理过期票据
	database.DB.Where("expires_at < ?", time.Now().Add(-24*time.Hour)).Delete(&models.PlayTicket{})

	c.JSON(http.StatusOK, gin.H{
		"ticket":     token,
		"expires_in": int(ticketTTL.Seconds()),
		"video_id":   video.ID,
	})
}

// ExchangePlayTicket 无会话接口：用票据换取限时流地址（单次使用）
func ExchangePlayTicket(c *gin.Context) {
	var req struct {
		Ticket string `json:"ticket" binding:"required"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "缺少票据", "code": "TICKET_REQUIRED"})
		return
	}
	req.Ticket = strings.TrimSpace(req.Ticket)
	if len(req.Ticket) < 16 || len(req.Ticket) > 128 {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "票据无效", "code": "TICKET_INVALID"})
		return
	}

	var ticket models.PlayTicket
	err := database.DB.Where("ticket_hash = ?", hashTicket(req.Ticket)).First(&ticket).Error
	if err != nil {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "票据无效", "code": "TICKET_INVALID"})
		return
	}
	if ticket.UsedAt != nil {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "票据已使用", "code": "TICKET_USED"})
		return
	}
	if time.Now().After(ticket.ExpiresAt) {
		c.JSON(http.StatusGone, gin.H{"error": "票据已过期", "code": "TICKET_EXPIRED"})
		return
	}

	var video models.Video
	if err := database.DB.First(&video, ticket.VideoID).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "视频不存在", "code": "VIDEO_NOT_FOUND"})
		return
	}

	now := time.Now()
	res := database.DB.Model(&models.PlayTicket{}).
		Where("id = ? AND used_at IS NULL", ticket.ID).
		Update("used_at", &now)
	if res.Error != nil || res.RowsAffected == 0 {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "票据已使用", "code": "TICKET_USED"})
		return
	}

	base := config.App.BaseURL
	if base == "" {
		scheme := "http"
		if c.Request.TLS != nil || strings.EqualFold(c.GetHeader("X-Forwarded-Proto"), "https") {
			scheme = "https"
		}
		base = fmt.Sprintf("%s://%s", scheme, c.Request.Host)
	}

	streamURL := fmt.Sprintf("%s/api/videos/%d/stream?st=%s", base, video.ID, makeStreamToken(video.ID))
	c.JSON(http.StatusOK, gin.H{
		"stream_url": streamURL,
		"expires_in": int(streamTokenTTL.Seconds()),
		"filename":   video.Filename,
		"video_id":   video.ID,
	})
}
