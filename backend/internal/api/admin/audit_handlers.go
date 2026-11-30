package admin

import (
	"encoding/csv"
	"net/http"
	"strconv"
	"strings"
	"time"

	"google-ai-proxy/internal/db"

	"github.com/gin-gonic/gin"
)

func recordAdminAction(c *gin.Context, action, targetType, targetID, details string) {
	entry := db.AdminAuditLog{
		OperatorID: strings.TrimSpace(c.GetString("adminOperatorID")),
		Action:     action, TargetType: targetType, TargetID: targetID, Details: details,
		IPAddress: c.ClientIP(), CreatedAt: time.Now(),
	}
	if entry.OperatorID != "" {
		if err := db.DB.Create(&entry).Error; err != nil {
			gin.DefaultErrorWriter.Write([]byte("admin audit insert failed: " + err.Error() + "\n"))
		}
	}
}

func ListAuditLogs(c *gin.Context) {
	limit, offset := parseListPagination(c)
	query := db.DB.Model(&db.AdminAuditLog{})
	var ok bool
	query, ok = applyDateRange(c, query, "created_at")
	if !ok {
		return
	}
	if action := strings.TrimSpace(c.Query("action")); action != "" {
		query = query.Where("action = ?", action)
	}
	if target := strings.TrimSpace(c.Query("target_type")); target != "" {
		query = query.Where("target_type = ?", target)
	}
	if keyword := strings.TrimSpace(c.Query("q")); keyword != "" {
		like := "%" + keyword + "%"
		query = query.Where("operator_id LIKE ? OR target_id LIKE ? OR details LIKE ? OR ip_address LIKE ?", like, like, like, like)
	}
	var total int64
	if err := query.Count(&total).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "查询审计记录失败"})
		return
	}
	var items []db.AdminAuditLog
	if err := query.Order("id DESC").Limit(limit).Offset(offset).Find(&items).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "查询审计记录失败"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"items": items, "total": total, "limit": limit, "offset": offset})
}

// ExportAuditLogs streams a bounded CSV export using the same filters as the list endpoint.
func ExportAuditLogs(c *gin.Context) {
	query := db.DB.Model(&db.AdminAuditLog{})
	var ok bool
	query, ok = applyDateRange(c, query, "created_at")
	if !ok {
		return
	}
	if action := strings.TrimSpace(c.Query("action")); action != "" {
		query = query.Where("action = ?", action)
	}
	if target := strings.TrimSpace(c.Query("target_type")); target != "" {
		query = query.Where("target_type = ?", target)
	}
	if keyword := strings.TrimSpace(c.Query("q")); keyword != "" {
		like := "%" + keyword + "%"
		query = query.Where("operator_id LIKE ? OR target_id LIKE ? OR details LIKE ? OR ip_address LIKE ?", like, like, like, like)
	}
	var items []db.AdminAuditLog
	if err := query.Order("id DESC").Limit(10000).Find(&items).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "导出审计记录失败"})
		return
	}
	c.Header("Content-Type", "text/csv; charset=utf-8")
	c.Header("Content-Disposition", `attachment; filename="admin-audit-logs.csv"`)
	writer := csv.NewWriter(c.Writer)
	_ = writer.Write([]string{"ID", "时间", "管理员", "操作", "对象类型", "对象 ID", "详情", "IP"})
	for _, item := range items {
		_ = writer.Write([]string{
			strconv.FormatUint(item.ID, 10), item.CreatedAt.Format(time.RFC3339), item.OperatorID,
			item.Action, item.TargetType, item.TargetID, item.Details, item.IPAddress,
		})
	}
	writer.Flush()
}
