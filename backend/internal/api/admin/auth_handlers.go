package admin

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"os"
	"strings"
	"time"

	"google-ai-proxy/internal/auth"
	"google-ai-proxy/internal/db"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

const adminSessionDuration = 12 * time.Hour

type adminLoginRequest struct {
	Username string `json:"username" binding:"required"`
	Password string `json:"password" binding:"required"`
}

func BootstrapAdmin() error {
	var count int64
	if err := db.DB.Model(&db.AdminUser{}).Count(&count).Error; err != nil {
		return err
	}
	if count > 0 {
		return nil
	}
	username := strings.TrimSpace(os.Getenv("ADMIN_USERNAME"))
	password := os.Getenv("ADMIN_PASSWORD")
	if username == "" || len([]rune(password)) < 12 {
		return nil
	}
	hash, err := auth.HashPassword(password)
	if err != nil {
		return err
	}
	now := time.Now()
	return db.DB.Create(&db.AdminUser{Username: username, PasswordHash: hash, Role: "owner", Status: "active", CreatedAt: now, UpdatedAt: now}).Error
}

func Login(c *gin.Context) {
	var req adminLoginRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "请输入管理员账号和密码"})
		return
	}
	username := strings.TrimSpace(req.Username)
	var user db.AdminUser
	if err := db.DB.Where("username = ?", username).First(&user).Error; err != nil {
		_ = db.DB.Create(&db.AdminLoginEvent{Username: username, Success: false, IPAddress: c.ClientIP(), UserAgent: c.GetHeader("User-Agent"), Reason: "账号不存在", CreatedAt: time.Now()}).Error
		c.JSON(http.StatusUnauthorized, gin.H{"error": "账号或密码错误"})
		return
	}
	now := time.Now()
	if user.Status != "active" || user.LockedUntil != nil && user.LockedUntil.After(now) {
		reason := "账号已停用"
		if user.LockedUntil != nil && user.LockedUntil.After(now) {
			reason = "账号临时锁定"
		}
		_ = db.DB.Create(&db.AdminLoginEvent{AdminID: user.ID, Username: user.Username, Success: false, IPAddress: c.ClientIP(), UserAgent: c.GetHeader("User-Agent"), Reason: reason, CreatedAt: now}).Error
		c.JSON(http.StatusUnauthorized, gin.H{"error": "账号暂不可登录，请稍后重试"})
		return
	}
	if !auth.CheckPassword(req.Password, user.PasswordHash) {
		_ = db.DB.Create(&db.AdminLoginEvent{AdminID: user.ID, Username: user.Username, Success: false, IPAddress: c.ClientIP(), UserAgent: c.GetHeader("User-Agent"), Reason: "密码错误", CreatedAt: time.Now()}).Error
		_ = db.DB.Transaction(func(tx *gorm.DB) error {
			var locked db.AdminUser
			if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).First(&locked, user.ID).Error; err != nil {
				return err
			}
			locked.FailedLoginCount++
			updates := map[string]interface{}{"failed_login_count": locked.FailedLoginCount, "updated_at": now}
			if locked.FailedLoginCount >= 5 {
				until := now.Add(15 * time.Minute)
				updates["locked_until"] = until
				updates["failed_login_count"] = 0
			}
			return tx.Model(&locked).Updates(updates).Error
		})
		c.JSON(http.StatusUnauthorized, gin.H{"error": "账号或密码错误"})
		return
	}

	if err := db.DB.Model(&user).Updates(map[string]interface{}{"failed_login_count": 0, "locked_until": nil, "last_login_at": now, "updated_at": now}).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "登录失败，请稍后重试"})
		return
	}
	rawToken := make([]byte, 32)
	if _, err := rand.Read(rawToken); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "登录失败，请稍后重试"})
		return
	}
	token := hex.EncodeToString(rawToken)
	tokenSum := sha256.Sum256([]byte(token))
	expiresAt := now.Add(adminSessionDuration)
	session := db.AdminSession{ID: uuid.NewString(), AdminID: user.ID, TokenHash: hex.EncodeToString(tokenSum[:]), ExpiresAt: expiresAt, CreatedAt: now, IPAddress: c.ClientIP(), UserAgent: c.GetHeader("User-Agent")}
	if err := db.DB.Create(&session).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "登录失败，请稍后重试"})
		return
	}
	recordAdminActionFor(user, c.ClientIP(), "admin.login", "admin", strings.TrimSpace(user.Username))
	_ = db.DB.Create(&db.AdminLoginEvent{AdminID: user.ID, Username: user.Username, Success: true, IPAddress: c.ClientIP(), UserAgent: c.GetHeader("User-Agent"), CreatedAt: now}).Error
	c.JSON(http.StatusOK, gin.H{"token": token, "expires_at": expiresAt, "admin": gin.H{"id": user.ID, "username": user.Username, "role": user.Role}})
}

func CurrentAdmin(c *gin.Context) {
	c.JSON(http.StatusOK, gin.H{"admin": gin.H{"id": c.GetUint64("adminID"), "username": c.GetString("adminUsername"), "role": c.GetString("adminRole")}})
}

func Logout(c *gin.Context) {
	if sessionID := c.GetString("adminSessionID"); sessionID != "" {
		now := time.Now()
		if err := db.DB.Model(&db.AdminSession{}).Where("id = ? AND revoked_at IS NULL", sessionID).Update("revoked_at", now).Error; err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "退出登录失败"})
			return
		}
		recordAdminAction(c, "admin.logout", "admin", sessionID, "管理员退出登录")
	}
	c.JSON(http.StatusOK, gin.H{"ok": true})
}

func recordAdminActionFor(user db.AdminUser, ip, action, targetType, targetID string) {
	entry := db.AdminAuditLog{OperatorID: "admin:" + strings.TrimSpace(user.Username), Action: action, TargetType: targetType, TargetID: targetID, IPAddress: ip, CreatedAt: time.Now()}
	_ = db.DB.Create(&entry).Error
}
