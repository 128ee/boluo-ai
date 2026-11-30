package admin

import (
	"net/http"
	"strings"
	"time"

	"google-ai-proxy/internal/auth"
	"google-ai-proxy/internal/db"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

type adminAccountRequest struct {
	Username string `json:"username"`
	Password string `json:"password"`
	Role     string `json:"role"`
	Status   string `json:"status"`
}

func ListAdminAccounts(c *gin.Context) {
	var users []db.AdminUser
	if err := db.DB.Order("id ASC").Find(&users).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "读取管理员列表失败"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"items": users})
}

func CreateAdminAccount(c *gin.Context) {
	var req adminAccountRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "管理员信息无效"})
		return
	}
	username := strings.TrimSpace(req.Username)
	if len([]rune(username)) < 3 || len([]rune(username)) > 80 || len([]rune(req.Password)) < 12 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "账号需为 3 至 80 个字符，密码至少 12 位"})
		return
	}
	if !validAdminRole(req.Role) || req.Role == "owner" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "新账号角色必须为 admin、operator 或 viewer"})
		return
	}
	hash, err := auth.HashPassword(req.Password)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "管理员创建失败"})
		return
	}
	now := time.Now()
	user := db.AdminUser{Username: username, PasswordHash: hash, Role: req.Role, Status: "active", CreatedAt: now, UpdatedAt: now}
	if err := db.DB.Create(&user).Error; err != nil {
		c.JSON(http.StatusConflict, gin.H{"error": "管理员创建失败，账号可能已存在"})
		return
	}
	recordAdminAction(c, "admin.account.create", "admin", user.Username, "创建管理员账号")
	c.JSON(http.StatusCreated, gin.H{"item": user})
}

func UpdateAdminAccount(c *gin.Context) {
	var req adminAccountRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "管理员信息无效"})
		return
	}
	var user db.AdminUser
	if err := db.DB.First(&user, c.Param("id")).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "管理员不存在"})
		return
	}
	if user.Role == "owner" || !validAdminRole(req.Role) || req.Role == "owner" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "不能修改所有者角色，目标角色无效"})
		return
	}
	if req.Status != "active" && req.Status != "disabled" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "账号状态无效"})
		return
	}
	now := time.Now()
	updates := map[string]interface{}{"role": req.Role, "status": req.Status, "updated_at": now}
	if req.Password != "" {
		if len([]rune(req.Password)) < 12 {
			c.JSON(http.StatusBadRequest, gin.H{"error": "密码至少 12 位"})
			return
		}
		hash, err := auth.HashPassword(req.Password)
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "密码更新失败"})
			return
		}
		updates["password_hash"] = hash
	}
	if err := db.DB.Transaction(func(tx *gorm.DB) error {
		if err := tx.Model(&user).Updates(updates).Error; err != nil {
			return err
		}
		if req.Status == "disabled" || req.Password != "" {
			return tx.Model(&db.AdminSession{}).Where("admin_id = ? AND revoked_at IS NULL", user.ID).Update("revoked_at", now).Error
		}
		return nil
	}); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "管理员更新失败"})
		return
	}
	user.Role = req.Role
	user.Status = req.Status
	recordAdminAction(c, "admin.account.update", "admin", user.Username, "更新管理员角色、状态或密码")
	c.JSON(http.StatusOK, gin.H{"item": user})
}

func RevokeAdminSessions(c *gin.Context) {
	var user db.AdminUser
	if err := db.DB.First(&user, c.Param("id")).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "管理员不存在"})
		return
	}
	now := time.Now()
	if err := db.DB.Model(&db.AdminSession{}).Where("admin_id = ? AND revoked_at IS NULL", user.ID).Update("revoked_at", now).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "撤销会话失败"})
		return
	}
	recordAdminAction(c, "admin.sessions.revoke", "admin", user.Username, "撤销管理员全部会话")
	c.JSON(http.StatusOK, gin.H{"ok": true})
}

func validAdminRole(role string) bool {
	return role == "owner" || role == "admin" || role == "operator" || role == "viewer"
}
