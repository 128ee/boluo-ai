package admin

import (
	"context"
	"encoding/csv"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"google-ai-proxy/internal/db"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

func ListAdminSecurity(c *gin.Context) {
	var events []db.AdminLoginEvent
	if err := db.DB.Order("id DESC").Limit(200).Find(&events).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "读取登录记录失败"})
		return
	}
	var sessions []db.AdminSession
	if err := db.DB.Where("revoked_at IS NULL AND expires_at > ?", time.Now()).Order("created_at DESC").Limit(200).Find(&sessions).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "读取管理员会话失败"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"events": events, "sessions": sessions})
}

func RevokeAdminSession(c *gin.Context) {
	result := db.DB.Model(&db.AdminSession{}).Where("id = ? AND revoked_at IS NULL", c.Param("id")).Update("revoked_at", time.Now())
	if result.Error != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "撤销会话失败"})
		return
	}
	if result.RowsAffected == 0 {
		c.JSON(http.StatusNotFound, gin.H{"error": "会话不存在或已撤销"})
		return
	}
	recordAdminAction(c, "admin.session.revoke", "admin_session", c.Param("id"), "撤销管理员会话")
	c.JSON(http.StatusOK, gin.H{"ok": true})
}

func ListAlertRules(c *gin.Context) {
	var rules []db.AlertRule
	var events []db.AlertEvent
	if err := db.DB.Order("id DESC").Find(&rules).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "读取告警规则失败"})
		return
	}
	if err := db.DB.Order("id DESC").Limit(100).Find(&events).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "读取告警事件失败"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"rules": rules, "events": events})
}

func SaveAlertRule(c *gin.Context) {
	var req db.AlertRule
	if err := c.ShouldBindJSON(&req); err != nil || strings.TrimSpace(req.Name) == "" || req.Threshold <= 0 || req.WindowMin < 1 || req.WindowMin > 1440 || !validAlertMetric(req.Metric) {
		c.JSON(http.StatusBadRequest, gin.H{"error": "告警规则参数无效"})
		return
	}
	if c.Param("id") != "" {
		id, err := strconv.ParseUint(c.Param("id"), 10, 64)
		if err != nil || id == 0 {
			c.JSON(http.StatusBadRequest, gin.H{"error": "告警规则 ID 无效"})
			return
		}
		req.ID = id
	}
	req.Name = strings.TrimSpace(req.Name)
	req.Channels = "in_app"
	req.UpdatedAt = time.Now()
	if req.ID == 0 {
		req.CreatedAt = req.UpdatedAt
		if err := db.DB.Create(&req).Error; err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "创建告警规则失败"})
			return
		}
	} else if err := db.DB.Model(&db.AlertRule{}).Where("id = ?", req.ID).Updates(map[string]interface{}{"name": req.Name, "metric": req.Metric, "threshold": req.Threshold, "window_min": req.WindowMin, "enabled": req.Enabled, "updated_at": req.UpdatedAt}).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "更新告警规则失败"})
		return
	}
	recordAdminAction(c, "alert.rule.save", "alert_rule", strconv.FormatUint(req.ID, 10), req.Metric)
	c.JSON(http.StatusOK, gin.H{"item": req})
}

func validAlertMetric(metric string) bool {
	return metric == "api_error_rate" || metric == "queued_tasks" || metric == "failed_tasks" || metric == "pending_orders"
}

func EvaluateAlerts(c *gin.Context) {
	triggered, err := evaluateAlertRules()
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "告警检查失败"})
		return
	}
	recordAdminAction(c, "alert.evaluate", "alert_event", "batch", fmt.Sprintf("triggered=%d", triggered))
	c.JSON(http.StatusOK, gin.H{"ok": true, "triggered": triggered})
}

var alertEvaluationMu sync.Mutex

func StartAlertEvaluator() {
	go func() {
		ticker := time.NewTicker(time.Minute)
		defer ticker.Stop()
		for range ticker.C {
			if _, err := evaluateAlertRules(); err != nil {
				log.Printf("alert evaluation failed: %v", err)
			}
		}
	}()
}

func evaluateAlertRules() (int, error) {
	alertEvaluationMu.Lock()
	defer alertEvaluationMu.Unlock()
	var rules []db.AlertRule
	if err := db.DB.Where("enabled = ?", true).Find(&rules).Error; err != nil {
		return 0, err
	}
	triggered := 0
	now := time.Now()
	for _, rule := range rules {
		if rule.LastTriggeredAt != nil && rule.LastTriggeredAt.After(now.Add(-time.Duration(rule.WindowMin)*time.Minute)) {
			continue
		}
		value, err := alertMetricValue(rule.Metric, rule.WindowMin)
		if err != nil {
			return triggered, err
		}
		if value < rule.Threshold {
			continue
		}
		var open int64
		db.DB.Model(&db.AlertEvent{}).Where("rule_id = ? AND status = ?", rule.ID, "open").Count(&open)
		if open > 0 {
			continue
		}
		rid := rule.ID
		event := db.AlertEvent{RuleID: &rid, Metric: rule.Metric, Severity: "warning", Title: rule.Name, Message: fmt.Sprintf("当前值 %.2f，阈值 %.2f", value, rule.Threshold), Status: "open", CreatedAt: now}
		if err := db.DB.Create(&event).Error; err != nil {
			return triggered, err
		}
		db.DB.Model(&rule).Update("last_triggered_at", now)
		triggered++
	}
	return triggered, nil
}

func alertMetricValue(metric string, window int) (float64, error) {
	cutoff := time.Now().Add(-time.Duration(window) * time.Minute)
	switch metric {
	case "api_error_rate":
		var total, errors int64
		if err := db.DB.Model(&db.APILog{}).Where("created_at >= ?", cutoff).Count(&total).Error; err != nil {
			return 0, err
		}
		if total == 0 {
			return 0, nil
		}
		if err := db.DB.Model(&db.APILog{}).Where("created_at >= ? AND response_code >= 400", cutoff).Count(&errors).Error; err != nil {
			return 0, err
		}
		return float64(errors) * 100 / float64(total), nil
	case "queued_tasks":
		var count int64
		err := db.DB.Model(&db.Generation{}).Where("status IN ?", []string{"queued", "generating", "running"}).Count(&count).Error
		return float64(count), err
	case "failed_tasks":
		var count int64
		err := db.DB.Model(&db.Generation{}).Where("status = ? AND updated_at >= ?", "failed", cutoff).Count(&count).Error
		return float64(count), err
	case "pending_orders":
		var count int64
		err := db.DB.Model(&db.PaymentOrder{}).Where("status = ? AND created_at >= ?", "pending", cutoff).Count(&count).Error
		return float64(count), err
	default:
		return 0, fmt.Errorf("unknown metric")
	}
}

func ResolveAlert(c *gin.Context) {
	result := db.DB.Model(&db.AlertEvent{}).Where("id = ? AND status = ?", c.Param("id"), "open").Updates(map[string]interface{}{"status": "resolved", "resolved_by": c.GetString("adminOperatorID"), "resolved_at": time.Now()})
	if result.Error != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "处理告警失败"})
		return
	}
	if result.RowsAffected == 0 {
		c.JSON(http.StatusNotFound, gin.H{"error": "未找到待处理告警"})
		return
	}
	recordAdminAction(c, "alert.resolve", "alert_event", c.Param("id"), "标记告警已处理")
	c.JSON(http.StatusOK, gin.H{"ok": true})
}

func ExportData(c *gin.Context) {
	kind := c.Query("kind")
	if kind != "users" && kind != "orders" && kind != "transactions" && kind != "generations" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "不支持的数据类型"})
		return
	}
	w := csv.NewWriter(c.Writer)
	c.Header("Content-Type", "text/csv; charset=utf-8")
	c.Header("Content-Disposition", fmt.Sprintf("attachment; filename=\"%s.csv\"", kind))
	write := func(row ...string) {
		for i, v := range row {
			if len(v) > 0 && strings.ContainsRune("=+-@", rune(v[0])) {
				row[i] = "'" + v
			}
		}
		_ = w.Write(row)
	}
	switch kind {
	case "users":
		write("id", "email", "nickname", "credits", "status", "email_verified", "created_at", "last_login_at")
		var rows []db.User
		if err := db.DB.Select("id,email,nickname,credits,status,email_verified,created_at,last_login_at").Order("id ASC").Limit(10000).Find(&rows).Error; err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "导出失败"})
			return
		}
		for _, x := range rows {
			last := ""
			if x.LastLoginAt != nil {
				last = x.LastLoginAt.Format(time.RFC3339)
			}
			write(strconv.FormatUint(x.ID, 10), x.Email, x.Nickname, strconv.Itoa(x.Credits), x.Status, strconv.FormatBool(x.EmailVerified), x.CreatedAt.Format(time.RFC3339), last)
		}
	case "orders":
		write("id", "user_id", "order_no", "provider", "provider_trade_no", "amount", "diamonds", "status", "created_at", "paid_at")
		var rows []db.PaymentOrder
		if err := db.DB.Order("id ASC").Limit(10000).Find(&rows).Error; err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "导出失败"})
			return
		}
		for _, x := range rows {
			paid := ""
			if x.PaidAt != nil {
				paid = x.PaidAt.Format(time.RFC3339)
			}
			write(strconv.FormatUint(x.ID, 10), strconv.FormatUint(x.UserID, 10), x.OrderNo, x.Provider, x.ProviderTradeNo, x.Amount, strconv.Itoa(x.Diamonds), x.Status, x.CreatedAt.Format(time.RFC3339), paid)
		}
	case "transactions":
		write("id", "user_id", "delta", "balance_after", "type", "source", "source_id", "note", "created_at")
		var rows []db.CreditTransaction
		if err := db.DB.Order("id ASC").Limit(10000).Find(&rows).Error; err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "导出失败"})
			return
		}
		for _, x := range rows {
			write(strconv.FormatUint(x.ID, 10), strconv.FormatUint(x.UserID, 10), strconv.Itoa(x.Delta), strconv.Itoa(x.BalanceAfter), x.Type, x.Source, x.SourceID, x.Note, x.CreatedAt.Format(time.RFC3339))
		}
	case "generations":
		write("id", "user_id", "type", "status", "credits_cost", "task_id", "error_msg", "created_at", "updated_at")
		var rows []db.Generation
		if err := db.DB.Select("id,user_id,type,status,credits_cost,task_id,error_msg,created_at,updated_at").Order("id ASC").Limit(10000).Find(&rows).Error; err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "导出失败"})
			return
		}
		for _, x := range rows {
			task := ""
			if x.TaskID != nil {
				task = *x.TaskID
			}
			write(strconv.FormatUint(x.ID, 10), strconv.FormatUint(x.UserID, 10), x.Type, x.Status, strconv.Itoa(x.CreditsCost), task, x.ErrorMsg, x.CreatedAt.Format(time.RFC3339), x.UpdatedAt.Format(time.RFC3339))
		}
	}
	w.Flush()
	recordAdminAction(c, "data.export", "csv", kind, "导出管理数据")
}

func CreateDatabaseBackup(c *gin.Context) {
	dir := strings.TrimSpace(os.Getenv("BACKUP_DIR"))
	if dir == "" {
		dir = filepath.Join(".", "backups")
	}
	if err := os.MkdirAll(dir, 0700); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "创建备份目录失败"})
		return
	}
	name := fmt.Sprintf("mysql-%s.sql", time.Now().Format("20060102-150405"))
	path := filepath.Join(dir, name)
	record := db.BackupRecord{Kind: "mysql", Path: name, Status: "running", CreatedBy: c.GetString("adminOperatorID"), CreatedAt: time.Now()}
	if err := db.DB.Create(&record).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "创建备份任务失败"})
		return
	}
	file, err := os.Create(path)
	if err == nil {
		defer file.Close()
		ctx, cancel := context.WithTimeout(c.Request.Context(), 15*time.Minute)
		defer cancel()
		cmd := exec.CommandContext(ctx, "mysqldump", "--single-transaction", "--quick", "--host="+envOr("DB_HOST", "localhost"), "--port="+envOr("DB_PORT", "3306"), "--user="+os.Getenv("DB_USER"), "--default-character-set=utf8mb4", os.Getenv("DB_NAME"))
		cmd.Env = append(os.Environ(), "MYSQL_PWD="+os.Getenv("DB_PASSWORD"))
		cmd.Stdout = file
		err = cmd.Run()
	}
	if err != nil {
		_ = os.Remove(path)
		db.DB.Model(&record).Updates(map[string]interface{}{"status": "failed", "error_msg": "mysqldump 执行失败，请检查服务端是否安装 mysqldump"})
		c.JSON(http.StatusServiceUnavailable, gin.H{"error": "数据库备份失败，请确认服务器已安装 mysqldump"})
		return
	}
	info, _ := os.Stat(path)
	size := int64(0)
	if info != nil {
		size = info.Size()
	}
	db.DB.Model(&record).Updates(map[string]interface{}{"status": "completed", "size": size})
	recordAdminAction(c, "backup.create", "backup", strconv.FormatUint(record.ID, 10), name)
	c.JSON(http.StatusCreated, gin.H{"item": gin.H{"id": record.ID, "kind": record.Kind, "size": size, "status": "completed", "created_at": record.CreatedAt}})
}

func ListBackups(c *gin.Context) {
	var items []db.BackupRecord
	if err := db.DB.Order("id DESC").Limit(100).Find(&items).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "读取备份记录失败"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"items": items})
}

func DownloadBackup(c *gin.Context) {
	var item db.BackupRecord
	if err := db.DB.First(&item, c.Param("id")).Error; err != nil || item.Status != "completed" {
		c.JSON(http.StatusNotFound, gin.H{"error": "备份不存在"})
		return
	}
	dir := os.Getenv("BACKUP_DIR")
	if dir == "" {
		dir = filepath.Join(".", "backups")
	}
	path := filepath.Join(dir, filepath.Base(item.Path))
	if _, err := os.Stat(path); err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "备份文件不存在"})
		return
	}
	c.FileAttachment(path, filepath.Base(item.Path))
}

func envOr(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

func TaskHealth(c *gin.Context) {
	mins, err := strconv.Atoi(c.DefaultQuery("stale_minutes", "60"))
	if err != nil || mins < 10 || mins > 10080 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "超时分钟数需在 10 至 10080 之间"})
		return
	}
	cutoff := time.Now().Add(-time.Duration(mins) * time.Minute)
	var items []db.Generation
	if err := db.DB.Where("status IN ? AND updated_at < ?", []string{"queued", "generating", "running"}, cutoff).Order("updated_at ASC").Limit(200).Find(&items).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "查询异常任务失败"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"items": items, "total": len(items), "stale_minutes": mins})
}

func RecoverStaleTasks(c *gin.Context) {
	var req struct {
		IDs          []uint64 `json:"ids" binding:"required"`
		StaleMinutes int      `json:"stale_minutes"`
	}
	if err := c.ShouldBindJSON(&req); err != nil || len(req.IDs) == 0 || len(req.IDs) > 100 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "请提供 1 至 100 个任务 ID"})
		return
	}
	if req.StaleMinutes < 10 || req.StaleMinutes > 10080 {
		req.StaleMinutes = 60
	}
	cutoff := time.Now().Add(-time.Duration(req.StaleMinutes) * time.Minute)
	processed := 0
	for _, id := range req.IDs {
		var refunded int
		err := db.DB.Transaction(func(tx *gorm.DB) error {
			var g db.Generation
			if e := tx.Clauses(clause.Locking{Strength: "UPDATE"}).First(&g, id).Error; e != nil {
				return e
			}
			if g.Status != "queued" && g.Status != "generating" && g.Status != "running" || !g.UpdatedAt.Before(cutoff) {
				return gorm.ErrInvalidData
			}
			refunded = g.CreditsCost
			if e := tx.Model(&g).Updates(map[string]interface{}{"status": "failed", "error_msg": "任务超过后台超时阈值，已自动结束", "updated_at": time.Now()}).Error; e != nil {
				return e
			}
			if refunded <= 0 {
				return nil
			}
			var user db.User
			if e := tx.Clauses(clause.Locking{Strength: "UPDATE"}).First(&user, g.UserID).Error; e != nil {
				return e
			}
			balance := user.Credits + refunded
			if e := tx.Model(&user).Update("credits", balance).Error; e != nil {
				return e
			}
			return tx.Create(&db.CreditTransaction{UserID: user.ID, Delta: refunded, BalanceAfter: balance, Type: "refund", Source: "task_watchdog", SourceID: strconv.FormatUint(id, 10), Note: "超时任务自动退款", CreatedAt: time.Now()}).Error
		})
		if err == nil {
			processed++
		}
	}
	recordAdminAction(c, "task.watchdog.recover", "generation", "batch", fmt.Sprintf("processed=%d", processed))
	c.JSON(http.StatusOK, gin.H{"ok": true, "processed": processed})
}

var _ = gorm.ErrRecordNotFound
