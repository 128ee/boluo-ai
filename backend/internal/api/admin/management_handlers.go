package admin

import (
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"google-ai-proxy/internal/auth"
	"google-ai-proxy/internal/db"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

type createLicensesRequest struct {
	Credits int        `json:"credits" binding:"required,min=1,max=100000000"`
	Count   int        `json:"count" binding:"required,min=1,max=500"`
	Expires *time.Time `json:"expires_at"`
}

func ListLicenses(c *gin.Context) {
	limit, offset := parseListPagination(c)
	query := db.DB.Model(&db.License{})
	if status := strings.TrimSpace(c.Query("status")); status != "" && status != "all" {
		if status != "active" && status != "disabled" && status != "redeemed" {
			c.JSON(http.StatusBadRequest, gin.H{"error": "兑换码状态无效"})
			return
		}
		query = query.Where("status = ?", status)
	}
	if keyword := strings.TrimSpace(c.Query("q")); keyword != "" {
		like := "%" + keyword + "%"
		query = query.Where("id LIKE ? OR CAST(redeemed_by AS CHAR) LIKE ?", like, like)
	}
	var total int64
	if err := query.Count(&total).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "查询兑换码失败"})
		return
	}
	var rows []db.License
	if err := query.Select("id", "balance", "status", "expires_at", "usage_count", "redeemed_by", "redeemed_at", "created_at", "updated_at").Order("created_at DESC").Limit(limit).Offset(offset).Find(&rows).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "查询兑换码失败"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"items": rows, "total": total, "limit": limit, "offset": offset})
}

func CreateLicenses(c *gin.Context) {
	var req createLicensesRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "钻石数量或生成数量无效"})
		return
	}
	if req.Expires != nil && !req.Expires.After(time.Now()) {
		c.JSON(http.StatusBadRequest, gin.H{"error": "兑换码有效期必须晚于当前时间"})
		return
	}
	now := time.Now()
	keys := make([]string, 0, req.Count)
	licenses := make([]db.License, 0, req.Count)
	for i := 0; i < req.Count; i++ {
		key, err := auth.GenerateLicenseKey(req.Credits)
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "生成兑换码失败"})
			return
		}
		claims, err := auth.ValidateLicenseKey(key)
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "生成兑换码失败"})
			return
		}
		keys = append(keys, key)
		licenses = append(licenses, db.License{ID: claims.ID, Balance: req.Credits, Status: db.LicenseStatusActive, ExpiresAt: req.Expires, OriginalKey: key, CreatedAt: now, UpdatedAt: now})
	}
	if err := db.DB.Create(&licenses).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "保存兑换码失败"})
		return
	}
	recordAdminAction(c, "license.create", "license", "batch", fmt.Sprintf("count=%d credits=%d", req.Count, req.Credits))
	c.JSON(http.StatusCreated, gin.H{"keys": keys, "count": len(keys)})
}

func UpdateLicenseStatus(c *gin.Context) {
	licenseID := strings.TrimSpace(c.Param("id"))
	if licenseID == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "兑换码 ID 无效"})
		return
	}
	var req struct {
		Status string `json:"status" binding:"required,oneof=active disabled"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "兑换码状态无效"})
		return
	}
	result := db.DB.Model(&db.License{}).Where("id = ? AND status <> ?", licenseID, db.LicenseStatusRedeemed).Updates(map[string]interface{}{"status": req.Status, "updated_at": time.Now()})
	if result.Error != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "更新兑换码状态失败"})
		return
	}
	if result.RowsAffected == 0 {
		var license db.License
		if err := db.DB.Select("id", "status").First(&license, "id = ?", licenseID).Error; err != nil {
			c.JSON(http.StatusNotFound, gin.H{"error": "兑换码不存在"})
			return
		}
		c.JSON(http.StatusConflict, gin.H{"error": "已兑换的兑换码不能更改状态"})
		return
	}
	recordAdminAction(c, "license.status.update", "license", licenseID, "status="+req.Status)
	c.JSON(http.StatusOK, gin.H{"ok": true})
}

func ListAdminNotifications(c *gin.Context) {
	limit, offset := parseListPagination(c)
	query := db.DB.Table("user_notifications AS notifications").Joins("LEFT JOIN users ON users.id = notifications.user_id")
	if raw := strings.TrimSpace(c.Query("user_id")); raw != "" {
		userID, err := strconv.ParseUint(raw, 10, 64)
		if err != nil || userID == 0 {
			c.JSON(http.StatusBadRequest, gin.H{"error": "用户 ID 无效"})
			return
		}
		query = query.Where("notifications.user_id = ?", userID)
	}
	if keyword := strings.TrimSpace(c.Query("q")); keyword != "" {
		like := "%" + keyword + "%"
		query = query.Where("notifications.title LIKE ? OR notifications.summary LIKE ? OR users.email LIKE ?", like, like, like)
	}
	var total int64
	if err := query.Count(&total).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "查询通知记录失败"})
		return
	}
	var items []struct {
		db.UserNotification
		UserEmail string `json:"user_email"`
	}
	if err := query.Select("notifications.*, users.email AS user_email").Order("notifications.id DESC").Limit(limit).Offset(offset).Scan(&items).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "查询通知记录失败"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"items": items, "total": total, "limit": limit, "offset": offset})
}

func SendAdminNotification(c *gin.Context) {
	var req struct {
		UserID  *uint64 `json:"user_id"`
		Title   string  `json:"title" binding:"required,max=200"`
		Summary string  `json:"summary" binding:"max=500"`
		Content string  `json:"content" binding:"max=6000"`
	}
	if err := c.ShouldBindJSON(&req); err != nil || strings.TrimSpace(req.Title) == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "通知标题或内容无效"})
		return
	}
	var users []db.User
	query := db.DB.Model(&db.User{}).Select("id")
	if req.UserID != nil {
		if *req.UserID == 0 {
			c.JSON(http.StatusBadRequest, gin.H{"error": "用户 ID 无效"})
			return
		}
		query = query.Where("id = ?", *req.UserID)
	}
	if err := query.Limit(100001).Find(&users).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "读取通知接收用户失败"})
		return
	}
	if len(users) == 0 || len(users) > 100000 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "未找到用户或通知接收人数超过 100000"})
		return
	}
	now := time.Now()
	rows := make([]db.UserNotification, 0, len(users))
	for _, user := range users {
		rows = append(rows, db.UserNotification{UserID: user.ID, Title: strings.TrimSpace(req.Title), Summary: strings.TrimSpace(req.Summary), Content: strings.TrimSpace(req.Content), CreatedAt: now, UpdatedAt: now})
	}
	if err := db.DB.Transaction(func(tx *gorm.DB) error { return tx.CreateInBatches(&rows, 500).Error }); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "发送通知失败"})
		return
	}
	targetID := "all"
	if req.UserID != nil {
		targetID = strconv.FormatUint(*req.UserID, 10)
	}
	recordAdminAction(c, "notification.send", "user", targetID, fmt.Sprintf("recipients=%d title=%s", len(rows), strings.TrimSpace(req.Title)))
	c.JSON(http.StatusCreated, gin.H{"ok": true, "sent": len(rows)})
}

func ListAPILogs(c *gin.Context) {
	limit, offset := parseListPagination(c)
	query := db.DB.Model(&db.APILog{})
	if endpoint := strings.TrimSpace(c.Query("endpoint")); endpoint != "" {
		query = query.Where("endpoint LIKE ?", "%"+endpoint+"%")
	}
	if code := strings.TrimSpace(c.Query("response_code")); code != "" {
		parsed, err := strconv.Atoi(code)
		if err != nil || parsed < 100 || parsed > 599 {
			c.JSON(http.StatusBadRequest, gin.H{"error": "HTTP 状态码无效"})
			return
		}
		query = query.Where("response_code = ?", parsed)
	}
	if userID := strings.TrimSpace(c.Query("user_id")); userID != "" {
		query = query.Where("user_id = ?", userID)
	}
	if start := strings.TrimSpace(c.Query("start_date")); start != "" {
		if _, err := time.Parse("2006-01-02", start); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "开始日期无效"})
			return
		}
		query = query.Where("created_at >= ?", start)
	}
	if end := strings.TrimSpace(c.Query("end_date")); end != "" {
		parsed, err := time.Parse("2006-01-02", end)
		if err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "结束日期无效"})
			return
		}
		query = query.Where("created_at < ?", parsed.AddDate(0, 0, 1))
	}
	var total int64
	if err := query.Count(&total).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "查询 API 日志失败"})
		return
	}
	var items []struct {
		ID           uint64    `json:"id"`
		UserID       string    `json:"user_id"`
		Endpoint     string    `json:"endpoint"`
		ResponseCode int       `json:"response_code"`
		DurationMs   int       `json:"duration_ms"`
		CreatedAt    time.Time `json:"created_at"`
	}
	if err := query.Select("id", "user_id", "endpoint", "response_code", "duration_ms", "created_at").Order("id DESC").Limit(limit).Offset(offset).Scan(&items).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "查询 API 日志失败"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"items": items, "total": total, "limit": limit, "offset": offset})
}
