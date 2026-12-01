package admin

import (
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	publicapi "google-ai-proxy/internal/api"
	"google-ai-proxy/internal/config"
	"google-ai-proxy/internal/db"
	"google-ai-proxy/internal/storage"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// GetDashboard returns compact operational totals for the admin landing page.
func GetDashboard(c *gin.Context) {
	var summary struct {
		UsersTotal        int64   `json:"users_total"`
		UsersToday        int64   `json:"users_today"`
		GenerationsTotal  int64   `json:"generations_total"`
		GenerationsToday  int64   `json:"generations_today"`
		PaidOrdersTotal   int64   `json:"paid_orders_total"`
		PendingOrders     int64   `json:"pending_orders"`
		ActiveUsers       int64   `json:"active_users"`
		FailedGenerations int64   `json:"failed_generations"`
		APICalls24Hours   int64   `json:"api_calls_24h"`
		APIErrors24Hours  int64   `json:"api_errors_24h"`
		APIErrorRate      float64 `json:"api_error_rate"`
		RevenueTotal      float64 `json:"revenue_total"`
		Revenue30Days     float64 `json:"revenue_30_days"`
	}
	today := time.Now().Format("2006-01-02")
	monthAgo := time.Now().AddDate(0, 0, -30)
	if err := db.DB.Model(&db.User{}).Count(&summary.UsersTotal).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "读取运营数据失败"})
		return
	}
	if err := db.DB.Model(&db.User{}).Where("created_at >= ?", today).Count(&summary.UsersToday).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "读取运营数据失败"})
		return
	}
	if err := db.DB.Model(&db.Generation{}).Count(&summary.GenerationsTotal).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "读取运营数据失败"})
		return
	}
	if err := db.DB.Model(&db.Generation{}).Where("created_at >= ?", today).Count(&summary.GenerationsToday).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "读取运营数据失败"})
		return
	}
	if err := db.DB.Model(&db.PaymentOrder{}).Where("status = ?", "paid").Count(&summary.PaidOrdersTotal).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "读取运营数据失败"})
		return
	}
	if err := db.DB.Model(&db.PaymentOrder{}).Where("status = ?", "pending").Count(&summary.PendingOrders).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "读取运营数据失败"})
		return
	}
	if err := db.DB.Model(&db.User{}).Where("status = ?", "active").Count(&summary.ActiveUsers).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "读取运营数据失败"})
		return
	}
	if err := db.DB.Model(&db.Generation{}).Where("status = ?", "failed").Count(&summary.FailedGenerations).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "读取运营数据失败"})
		return
	}
	dayAgo := time.Now().Add(-24 * time.Hour)
	if err := db.DB.Model(&db.APILog{}).Where("created_at >= ?", dayAgo).Count(&summary.APICalls24Hours).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "读取运营数据失败"})
		return
	}
	if err := db.DB.Model(&db.APILog{}).Where("created_at >= ? AND response_code >= 400", dayAgo).Count(&summary.APIErrors24Hours).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "读取运营数据失败"})
		return
	}
	if summary.APICalls24Hours > 0 {
		summary.APIErrorRate = float64(summary.APIErrors24Hours) * 100 / float64(summary.APICalls24Hours)
	}
	var revenue struct {
		Total  float64
		Recent float64
	}
	if err := db.DB.Model(&db.PaymentOrder{}).Select("COALESCE(SUM(CAST(amount AS DECIMAL(12,2))), 0) AS total, COALESCE(SUM(CASE WHEN paid_at >= ? THEN CAST(amount AS DECIMAL(12,2)) ELSE 0 END), 0) AS recent", monthAgo).Where("status = ?", "paid").Scan(&revenue).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "读取运营数据失败"})
		return
	}
	summary.RevenueTotal, summary.Revenue30Days = revenue.Total, revenue.Recent
	c.JSON(http.StatusOK, gin.H{"summary": summary})
}

type creditAdminItem struct {
	db.CreditTransaction
	UserEmail string `json:"user_email"`
}

func ListCreditTransactions(c *gin.Context) {
	limit, offset := parseListPagination(c)
	query := db.DB.Table("credit_transactions AS transactions").Joins("JOIN users ON users.id = transactions.user_id")
	if raw := strings.TrimSpace(c.Query("user_id")); raw != "" {
		id, err := strconv.ParseUint(raw, 10, 64)
		if err != nil || id == 0 {
			c.JSON(http.StatusBadRequest, gin.H{"error": "用户 ID 无效"})
			return
		}
		query = query.Where("transactions.user_id = ?", id)
	}
	if kind := strings.TrimSpace(c.Query("type")); kind != "" && kind != "all" {
		query = query.Where("transactions.type = ?", kind)
	}
	if q := strings.TrimSpace(c.Query("q")); q != "" {
		like := "%" + q + "%"
		query = query.Where("users.email LIKE ? OR transactions.source_id LIKE ? OR transactions.note LIKE ? OR CAST(transactions.user_id AS CHAR) LIKE ?", like, like, like, like)
	}
	var total int64
	if err := query.Count(&total).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "查询钻石流水失败"})
		return
	}
	var rows []creditAdminItem
	if err := query.Select("transactions.*, users.email AS user_email").Order("transactions.id DESC").Limit(limit).Offset(offset).Scan(&rows).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "查询钻石流水失败"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"items": rows, "total": total, "limit": limit, "offset": offset})
}

func TestIntegration(c *gin.Context) {
	var req struct {
		Provider string `json:"provider" binding:"required"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "请选择要测试的接口"})
		return
	}
	client := &http.Client{Timeout: 8 * time.Second}
	var endpoint, label, apiKey string
	switch req.Provider {
	case "sub2api":
		imageEndpoint := strings.TrimRight(config.GetSub2APIImageBaseURL(), "/") + "/v1/models"
		videoEndpoint := strings.TrimRight(config.GetSub2APIVideoBaseURL(), "/") + "/v1/models"
		imageKey, videoKey := config.GetSub2APIImageKey(), config.GetSub2APIVideoKey()
		if config.GetSub2APIImageBaseURL() == "" || imageKey == "" {
			endpoint, apiKey = videoEndpoint, videoKey
		} else {
			endpoint, apiKey = imageEndpoint, imageKey
		}
		label = "Sub2API"
	case "sub2api_image":
		endpoint = strings.TrimRight(config.GetSub2APIImageBaseURL(), "/") + "/v1/models"
		label, apiKey = "Sub2API 图片通道", config.GetSub2APIImageKey()
	case "sub2api_video":
		endpoint = strings.TrimRight(config.GetSub2APIVideoBaseURL(), "/") + "/v1/models"
		label, apiKey = "Sub2API 视频通道", config.GetSub2APIVideoKey()
	case "rainbow_epay":
		endpoint = config.GetRainbowEpayBaseURL()
		label = "彩虹易支付网关"
	case "deepseek":
		endpoint = strings.TrimRight(config.GetDeepSeekBaseURL(), "/") + "/models"
		label, apiKey = "DeepSeek", config.GetDeepSeekAPIKey()
	case "google":
		endpoint = strings.TrimRight(config.GetGoogleBaseURL(), "/") + "/models?key=" + url.QueryEscape(config.GetGoogleAPIKey())
		label = "Google Gemini"
	case "volcengine":
		endpoint = strings.TrimRight(config.GetVolcengineBaseURL(), "/") + "/models"
		label, apiKey = "火山引擎", config.GetVolcengineAPIKey()
	case "smtp":
		host, port := config.GetSMTPHost(), config.GetSMTPPort()
		conn, err := (&net.Dialer{Timeout: 8 * time.Second}).Dial("tcp", net.JoinHostPort(host, port))
		if err != nil {
			c.JSON(http.StatusOK, gin.H{"ok": false, "message": fmt.Sprintf("SMTP 连接失败: %v", err)})
			return
		}
		_ = conn.Close()
		c.JSON(http.StatusOK, gin.H{"ok": true, "message": "SMTP 服务器端口可连接，尚未验证账号认证"})
		return
	case "oss":
		if err := storage.InitOSS(); err != nil {
			c.JSON(http.StatusOK, gin.H{"ok": false, "message": "OSS 配置或客户端初始化失败，请检查必填项"})
			return
		}
		c.JSON(http.StatusOK, gin.H{"ok": true, "message": "OSS 客户端初始化成功，未执行对象上传"})
		return
	default:
		c.JSON(http.StatusBadRequest, gin.H{"error": "不支持的接口类型"})
		return
	}
	if endpoint == "" {
		c.JSON(http.StatusOK, gin.H{"ok": false, "message": label + " 未配置接口地址"})
		return
	}
	request, err := http.NewRequest(http.MethodGet, endpoint, nil)
	if err != nil {
		c.JSON(http.StatusOK, gin.H{"ok": false, "message": label + " 地址无效"})
		return
	}
	if apiKey != "" {
		request.Header.Set("Authorization", "Bearer "+apiKey)
	}
	response, err := client.Do(request)
	if err != nil {
		c.JSON(http.StatusOK, gin.H{"ok": false, "message": label + " 请求失败，请检查地址及网络"})
		return
	}
	defer response.Body.Close()
	ok := response.StatusCode >= 200 && response.StatusCode < 300
	message := fmt.Sprintf("%s 返回 HTTP %d", label, response.StatusCode)
	if req.Provider == "rainbow_epay" && response.StatusCode < 500 {
		ok = true
		message = fmt.Sprintf("网关可访问 (HTTP %d)，未验证商户密钥", response.StatusCode)
	}
	c.JSON(http.StatusOK, gin.H{"ok": ok, "message": message})
}

type generationAdminItem struct {
	db.Generation
	UserEmail string `json:"user_email"`
}

// QueryPaymentOrder reconciles a pending order against the configured gateway.
func QueryPaymentOrder(c *gin.Context) {
	orderNo := strings.TrimSpace(c.Param("orderNo"))
	if orderNo == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "订单号不能为空"})
		return
	}
	order, fulfilled, err := publicapi.QueryAndFulfillPaymentOrder(orderNo)
	if err != nil {
		if err == gorm.ErrRecordNotFound {
			c.JSON(http.StatusNotFound, gin.H{"error": "订单不存在"})
			return
		}
		c.JSON(http.StatusBadGateway, gin.H{"error": "查单失败，请检查支付网关配置或稍后重试"})
		return
	}
	recordAdminAction(c, "payment.order.query", "payment_order", orderNo, "主动查单，fulfilled="+strconv.FormatBool(fulfilled))
	c.JSON(http.StatusOK, gin.H{"ok": true, "fulfilled": fulfilled, "status": order.Status})
}

// ReconcilePaymentOrders checks a bounded batch of pending orders with the
// configured payment provider and fulfills orders that are already paid.
func ReconcilePaymentOrders(c *gin.Context) {
	limit := 50
	if raw := strings.TrimSpace(c.Query("limit")); raw != "" {
		parsed, err := strconv.Atoi(raw)
		if err != nil || parsed < 1 {
			c.JSON(http.StatusBadRequest, gin.H{"error": "对账数量无效"})
			return
		}
		if parsed < limit {
			limit = parsed
		}
	}
	if limit > 100 {
		limit = 100
	}
	var orders []db.PaymentOrder
	if err := db.DB.Where("status = ?", "pending").Order("id ASC").Limit(limit).Find(&orders).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "读取待支付订单失败"})
		return
	}
	checked, fulfilled, failed := 0, 0, 0
	failures := make([]gin.H, 0)
	for _, candidate := range orders {
		checked++
		_, wasFulfilled, err := publicapi.QueryAndFulfillPaymentOrder(candidate.OrderNo)
		if err != nil {
			failed++
			failures = append(failures, gin.H{"order_no": candidate.OrderNo, "error": "查单失败"})
			continue
		}
		if wasFulfilled {
			fulfilled++
		}
	}
	details := fmt.Sprintf("批量支付对账 checked=%d fulfilled=%d failed=%d", checked, fulfilled, failed)
	recordAdminAction(c, "payment.order.reconcile", "payment_order", "batch", details)
	c.JSON(http.StatusOK, gin.H{"ok": true, "checked": checked, "fulfilled": fulfilled, "failed": failed, "failures": failures})
}

type paymentAdminItem struct {
	db.PaymentOrder
	UserEmail string `json:"user_email"`
}

func ListGenerations(c *gin.Context) {
	limit, offset := parseListPagination(c)
	query := db.DB.Model(&db.Generation{})
	var ok bool
	query, ok = applyDateRange(c, query, "created_at")
	if !ok {
		return
	}
	if status := strings.TrimSpace(c.Query("status")); status != "" && status != "all" {
		query = query.Where("status = ?", status)
	}
	if kind := strings.TrimSpace(c.Query("type")); kind != "" && kind != "all" {
		query = query.Where("type = ?", kind)
	}
	if raw := strings.TrimSpace(c.Query("user_id")); raw != "" {
		id, err := strconv.ParseUint(raw, 10, 64)
		if err != nil || id == 0 {
			c.JSON(http.StatusBadRequest, gin.H{"error": "用户 ID 无效"})
			return
		}
		query = query.Where("user_id = ?", id)
	}
	if q := strings.TrimSpace(c.Query("q")); q != "" {
		like := "%" + q + "%"
		query = query.Where("prompt LIKE ? OR task_id LIKE ?", like, like)
	}
	var total int64
	if err := query.Count(&total).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "查询生成任务失败"})
		return
	}
	var rows []db.Generation
	if err := query.Order("id DESC").Limit(limit).Offset(offset).Find(&rows).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "查询生成任务失败"})
		return
	}
	items := make([]generationAdminItem, 0, len(rows))
	for _, row := range rows {
		var user db.User
		db.DB.Select("id", "email").First(&user, row.UserID)
		items = append(items, generationAdminItem{Generation: row, UserEmail: user.Email})
	}
	c.JSON(http.StatusOK, gin.H{"items": items, "total": total, "limit": limit, "offset": offset})
}

// GetGeneration returns a complete task record for support and troubleshooting.
func GetGeneration(c *gin.Context) {
	id, err := strconv.ParseUint(strings.TrimSpace(c.Param("id")), 10, 64)
	if err != nil || id == 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "任务 ID 无效"})
		return
	}
	var row db.Generation
	if err := db.DB.First(&row, id).Error; err != nil {
		if err == gorm.ErrRecordNotFound {
			c.JSON(http.StatusNotFound, gin.H{"error": "生成任务不存在"})
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{"error": "查询生成任务失败"})
		return
	}
	var user db.User
	db.DB.Select("id", "email", "nickname").First(&user, row.UserID)
	c.JSON(http.StatusOK, gin.H{
		"generation": row,
		"user":       gin.H{"id": user.ID, "email": user.Email, "nickname": user.Nickname},
	})
}

// ForceFailGeneration marks an unfinished generation as failed and refunds its
// charged credits in one transaction. This is intended for support staff when
// a provider task is permanently stuck or must be abandoned.
func ForceFailGeneration(c *gin.Context) {
	id, err := strconv.ParseUint(strings.TrimSpace(c.Param("id")), 10, 64)
	if err != nil || id == 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "任务 ID 无效"})
		return
	}
	var req struct {
		Reason string `json:"reason"`
	}
	reason := "管理员强制结束任务并退款"
	if err := c.ShouldBindJSON(&req); err == nil && strings.TrimSpace(req.Reason) != "" {
		reason = strings.TrimSpace(req.Reason)
	}
	if len([]rune(reason)) > 255 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "处理原因不能超过 255 个字符"})
		return
	}

	var generation db.Generation
	var refunded int
	err = db.DB.Transaction(func(tx *gorm.DB) error {
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).First(&generation, id).Error; err != nil {
			return err
		}
		if generation.Status == "success" || generation.Status == "failed" || generation.Status == "expired" {
			return gorm.ErrInvalidData
		}
		refunded = generation.CreditsCost
		if err := tx.Model(&db.Generation{}).Where("id = ?", id).Updates(map[string]interface{}{
			"status":     "failed",
			"error_msg":  reason,
			"updated_at": time.Now(),
		}).Error; err != nil {
			return err
		}
		if refunded <= 0 {
			return nil
		}
		var user db.User
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).First(&user, generation.UserID).Error; err != nil {
			return err
		}
		balance := user.Credits + refunded
		if err := tx.Model(&db.User{}).Where("id = ?", user.ID).Updates(map[string]interface{}{
			"credits":    balance,
			"updated_at": time.Now(),
		}).Error; err != nil {
			return err
		}
		return tx.Create(&db.CreditTransaction{
			UserID:       user.ID,
			Delta:        refunded,
			BalanceAfter: balance,
			Type:         "refund",
			Source:       "admin_generation",
			SourceID:     strconv.FormatUint(id, 10),
			Note:         reason,
			CreatedAt:    time.Now(),
		}).Error
	})
	if err != nil {
		if err == gorm.ErrRecordNotFound {
			c.JSON(http.StatusNotFound, gin.H{"error": "生成任务不存在"})
			return
		}
		if err == gorm.ErrInvalidData {
			c.JSON(http.StatusConflict, gin.H{"error": "任务已经结束，不能重复处理"})
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{"error": "结束任务失败，请稍后重试"})
		return
	}
	recordAdminAction(c, "generation.force_fail", "generation", strconv.FormatUint(id, 10), fmt.Sprintf("refund=%d reason=%s", refunded, reason))
	c.JSON(http.StatusOK, gin.H{"ok": true, "status": "failed", "refunded": refunded})
}

// RetryGeneration submits a new paid generation using the source task settings.
func RetryGeneration(c *gin.Context) {
	id, err := strconv.ParseUint(strings.TrimSpace(c.Param("id")), 10, 64)
	if err != nil || id == 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "任务 ID 无效"})
		return
	}
	result, err := publicapi.RetryGeneration(id)
	if err != nil {
		switch {
		case errors.Is(err, publicapi.ErrGenerationNotFound):
			c.JSON(http.StatusNotFound, gin.H{"error": "生成任务不存在"})
		case errors.Is(err, publicapi.ErrGenerationNotRetryable):
			c.JSON(http.StatusConflict, gin.H{"error": "仅失败或已过期的图片、视频任务可以重试"})
		case errors.Is(err, publicapi.ErrRetryInProgress):
			c.JSON(http.StatusConflict, gin.H{"error": "该任务已有重试任务正在执行"})
		case errors.Is(err, publicapi.ErrInsufficientCredits):
			c.JSON(http.StatusPaymentRequired, gin.H{"error": "用户钻石余额不足，无法按原费用重试"})
		case errors.Is(err, publicapi.ErrRetryProvider):
			c.JSON(http.StatusServiceUnavailable, gin.H{"error": "原任务使用的模型当前不可用，无法重试"})
		case errors.Is(err, publicapi.ErrRetryExecutionFailed):
			response := gin.H{"error": "服务商创建任务失败，已自动退款"}
			if result != nil && result.Generation != nil {
				response["task_id"] = result.Generation.ID
				response["refunded"] = result.Credits
			}
			c.JSON(http.StatusBadGateway, response)
		default:
			c.JSON(http.StatusInternalServerError, gin.H{"error": "创建重试任务失败"})
		}
		return
	}
	if result.Generation.Status == "failed" {
		c.JSON(http.StatusBadGateway, gin.H{"error": "服务商创建任务失败，已自动退款", "task_id": result.Generation.ID, "refunded": result.Credits})
		return
	}
	recordAdminAction(c, "generation.retry", "generation", strconv.FormatUint(id, 10), fmt.Sprintf("new_task_id=%d credits=%d", result.Generation.ID, result.Credits))
	c.JSON(http.StatusAccepted, gin.H{"ok": true, "task_id": result.Generation.ID, "status": result.Generation.Status, "credits_spent": result.Credits})
}

func ListPaymentOrders(c *gin.Context) {
	limit, offset := parseListPagination(c)
	query := db.DB.Model(&db.PaymentOrder{})
	var ok bool
	query, ok = applyDateRange(c, query, "created_at")
	if !ok {
		return
	}
	if status := strings.TrimSpace(c.Query("status")); status != "" && status != "all" {
		query = query.Where("status = ?", status)
	}
	if provider := strings.TrimSpace(c.Query("provider")); provider != "" && provider != "all" {
		query = query.Where("provider = ?", provider)
	}
	if raw := strings.TrimSpace(c.Query("user_id")); raw != "" {
		id, err := strconv.ParseUint(raw, 10, 64)
		if err != nil || id == 0 {
			c.JSON(http.StatusBadRequest, gin.H{"error": "用户 ID 无效"})
			return
		}
		query = query.Where("user_id = ?", id)
	}
	if q := strings.TrimSpace(c.Query("q")); q != "" {
		like := "%" + q + "%"
		query = query.Where("order_no LIKE ? OR provider_trade_no LIKE ? OR plan_name LIKE ?", like, like, like)
	}
	var total int64
	if err := query.Count(&total).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "查询支付订单失败"})
		return
	}
	var rows []db.PaymentOrder
	if err := query.Order("id DESC").Limit(limit).Offset(offset).Find(&rows).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "查询支付订单失败"})
		return
	}
	items := make([]paymentAdminItem, 0, len(rows))
	for _, row := range rows {
		var user db.User
		db.DB.Select("id", "email").First(&user, row.UserID)
		items = append(items, paymentAdminItem{PaymentOrder: row, UserEmail: user.Email})
	}
	c.JSON(http.StatusOK, gin.H{"items": items, "total": total, "limit": limit, "offset": offset})
}
