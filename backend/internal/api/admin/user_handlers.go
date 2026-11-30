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
	"gorm.io/gorm/clause"
)

type updateUserStatusRequest struct {
	Status string `json:"status" binding:"required"`
}

type adjustUserCreditsRequest struct {
	Delta int    `json:"delta" binding:"required"`
	Note  string `json:"note"`
}

type updateUserProfileRequest struct {
	Nickname      *string `json:"nickname"`
	EmailVerified *bool   `json:"email_verified"`
}

type resetUserPasswordRequest struct {
	Password string `json:"password" binding:"required"`
}

func parseUserID(c *gin.Context) (uint64, bool) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil || id == 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "用户 ID 无效"})
		return 0, false
	}
	return id, true
}

func userSummary(user db.User) gin.H {
	return gin.H{
		"id":             user.ID,
		"email":          user.Email,
		"nickname":       user.Nickname,
		"avatar":         user.Avatar,
		"credits":        user.Credits,
		"total_redeemed": user.TotalRedeemed,
		"usage_count":    user.UsageCount,
		"status":         user.Status,
		"email_verified": user.EmailVerified,
		"invite_code":    user.InviteCode,
		"invited_by":     user.InvitedBy,
		"invite_count":   user.InviteCount,
		"last_login_at":  user.LastLoginAt,
		"created_at":     user.CreatedAt,
		"updated_at":     user.UpdatedAt,
	}
}

// ListUsers lists accounts for operations and support.
func ListUsers(c *gin.Context) {
	limit, offset := parseListPagination(c)
	status := strings.ToLower(strings.TrimSpace(c.Query("status")))
	keyword := strings.TrimSpace(c.Query("q"))

	query := db.DB.Model(&db.User{})
	if status != "" && status != "all" {
		if status != "active" && status != "disabled" && status != "banned" {
			c.JSON(http.StatusBadRequest, gin.H{"error": "用户状态无效"})
			return
		}
		query = query.Where("status = ?", status)
	}
	if keyword != "" {
		like := "%" + keyword + "%"
		if id, err := strconv.ParseUint(keyword, 10, 64); err == nil && id > 0 {
			query = query.Where("(id = ? OR email LIKE ? OR nickname LIKE ? OR invite_code LIKE ?)", id, like, like, like)
		} else {
			query = query.Where("(email LIKE ? OR nickname LIKE ? OR invite_code LIKE ?)", like, like, like)
		}
	}

	var total int64
	if err := query.Count(&total).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "查询用户失败"})
		return
	}
	var users []db.User
	if err := query.Select("id", "email", "nickname", "avatar", "credits", "total_redeemed", "usage_count", "status", "email_verified", "invite_code", "invited_by", "invite_count", "last_login_at", "created_at", "updated_at").Order("id DESC").Limit(limit).Offset(offset).Find(&users).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "查询用户失败"})
		return
	}
	items := make([]gin.H, 0, len(users))
	for _, user := range users {
		items = append(items, userSummary(user))
	}
	c.JSON(http.StatusOK, gin.H{"items": items, "total": total, "limit": limit, "offset": offset})
}

// GetUser returns account details and recent credit transactions.
func GetUser(c *gin.Context) {
	id, ok := parseUserID(c)
	if !ok {
		return
	}
	var user db.User
	if err := db.DB.First(&user, id).Error; err != nil {
		if err == gorm.ErrRecordNotFound {
			c.JSON(http.StatusNotFound, gin.H{"error": "用户不存在"})
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{"error": "查询用户失败"})
		return
	}
	var generations int64
	db.DB.Model(&db.Generation{}).Where("user_id = ?", id).Count(&generations)
	var invitations int64
	db.DB.Model(&db.InvitationRecord{}).Where("inviter_id = ?", id).Count(&invitations)
	var transactions []db.CreditTransaction
	db.DB.Where("user_id = ?", id).Order("id DESC").Limit(30).Find(&transactions)
	var notes []db.UserNote
	db.DB.Where("user_id = ?", id).Order("id DESC").Limit(50).Find(&notes)
	c.JSON(http.StatusOK, gin.H{"user": userSummary(user), "stats": gin.H{"generations": generations, "invitations": invitations}, "transactions": transactions, "notes": notes})
}

func AddUserNote(c *gin.Context) {
	id, ok := parseUserID(c)
	if !ok {
		return
	}
	var req struct {
		Content string `json:"content" binding:"required"`
	}
	if err := c.ShouldBindJSON(&req); err != nil || strings.TrimSpace(req.Content) == "" || len([]rune(req.Content)) > 2000 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "备注内容无效"})
		return
	}
	note := db.UserNote{UserID: id, OperatorID: c.GetString("adminOperatorID"), Content: strings.TrimSpace(req.Content), CreatedAt: time.Now()}
	if err := db.DB.Create(&note).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "保存用户备注失败"})
		return
	}
	recordAdminAction(c, "user.note.create", "user", c.Param("id"), "添加客服备注")
	c.JSON(http.StatusCreated, gin.H{"item": note})
}

func RevokeUserSessions(c *gin.Context) {
	id, ok := parseUserID(c)
	if !ok {
		return
	}
	result := db.DB.Model(&db.User{}).Where("id = ?", id).UpdateColumn("token_version", gorm.Expr("token_version + 1"))
	if result.Error != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "强制注销用户失败"})
		return
	}
	if result.RowsAffected == 0 {
		c.JSON(http.StatusNotFound, gin.H{"error": "用户不存在"})
		return
	}
	recordAdminAction(c, "user.sessions.revoke", "user", c.Param("id"), "强制注销全部用户会话")
	c.JSON(http.StatusOK, gin.H{"ok": true})
}

// UpdateUserStatus enables or disables an account.
func UpdateUserStatus(c *gin.Context) {
	id, ok := parseUserID(c)
	if !ok {
		return
	}
	var req updateUserStatusRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "请求格式无效"})
		return
	}
	status := strings.ToLower(strings.TrimSpace(req.Status))
	if status != "active" && status != "disabled" && status != "banned" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "用户状态无效"})
		return
	}
	result := db.DB.Model(&db.User{}).Where("id = ?", id).Updates(map[string]interface{}{"status": status, "updated_at": time.Now()})
	if result.Error != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "更新用户状态失败"})
		return
	}
	var exists bool
	if err := db.DB.Model(&db.User{}).Select("count(*) > 0").Where("id = ?", id).Find(&exists).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "查询用户失败"})
		return
	}
	if !exists {
		c.JSON(http.StatusNotFound, gin.H{"error": "用户不存在"})
		return
	}
	recordAdminAction(c, "user.status.update", "user", c.Param("id"), status)
	c.JSON(http.StatusOK, gin.H{"ok": true, "status": status})
}

// UpdateUserProfile updates safe support fields without exposing credentials.
func UpdateUserProfile(c *gin.Context) {
	id, ok := parseUserID(c)
	if !ok {
		return
	}
	var req updateUserProfileRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "请求格式无效"})
		return
	}
	updates := map[string]interface{}{"updated_at": time.Now()}
	if req.Nickname != nil {
		nickname := strings.TrimSpace(*req.Nickname)
		if len([]rune(nickname)) > 100 {
			c.JSON(http.StatusBadRequest, gin.H{"error": "昵称长度不能超过 100 个字符"})
			return
		}
		updates["nickname"] = nickname
	}
	if req.EmailVerified != nil {
		updates["email_verified"] = *req.EmailVerified
	}
	if len(updates) == 1 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "没有可更新的字段"})
		return
	}
	result := db.DB.Model(&db.User{}).Where("id = ?", id).Updates(updates)
	if result.Error != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "更新用户资料失败"})
		return
	}
	if result.RowsAffected == 0 {
		c.JSON(http.StatusNotFound, gin.H{"error": "用户不存在"})
		return
	}
	recordAdminAction(c, "user.profile.update", "user", c.Param("id"), "更新昵称或邮箱验证状态")
	c.JSON(http.StatusOK, gin.H{"ok": true})
}

// ResetUserPassword lets support staff reset a user's password.
func ResetUserPassword(c *gin.Context) {
	id, ok := parseUserID(c)
	if !ok {
		return
	}
	var req resetUserPasswordRequest
	if err := c.ShouldBindJSON(&req); err != nil || len([]rune(req.Password)) < 6 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "密码长度至少 6 位"})
		return
	}
	hash, err := auth.HashPassword(req.Password)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "密码处理失败"})
		return
	}
	result := db.DB.Model(&db.User{}).Where("id = ?", id).Updates(map[string]interface{}{"password_hash": hash, "updated_at": time.Now()})
	if result.Error != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "重置密码失败"})
		return
	}
	if result.RowsAffected == 0 {
		c.JSON(http.StatusNotFound, gin.H{"error": "用户不存在"})
		return
	}
	recordAdminAction(c, "user.password.reset", "user", c.Param("id"), "管理员重置了用户密码")
	c.JSON(http.StatusOK, gin.H{"ok": true})
}

// AdjustUserCredits changes a balance and creates an auditable ledger row.
func AdjustUserCredits(c *gin.Context) {
	id, ok := parseUserID(c)
	if !ok {
		return
	}
	var req adjustUserCreditsRequest
	if err := c.ShouldBindJSON(&req); err != nil || req.Delta == 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "钻石变更数量不能为 0"})
		return
	}
	note := strings.TrimSpace(req.Note)
	if len([]rune(note)) > 255 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "备注不能超过 255 个字符"})
		return
	}
	var balance int
	err := db.DB.Transaction(func(tx *gorm.DB) error {
		var user db.User
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).First(&user, id).Error; err != nil {
			return err
		}
		if user.Credits+req.Delta < 0 {
			return fmt.Errorf("余额不足以执行扣减")
		}
		balance = user.Credits + req.Delta
		if err := tx.Model(&db.User{}).Where("id = ?", id).Updates(map[string]interface{}{"credits": balance, "updated_at": time.Now()}).Error; err != nil {
			return err
		}
		return tx.Create(&db.CreditTransaction{UserID: id, Delta: req.Delta, BalanceAfter: balance, Type: "admin_adjustment", Source: "admin", SourceID: c.GetString("adminOperatorID"), Note: note, CreatedAt: time.Now()}).Error
	})
	if err != nil {
		if err == gorm.ErrRecordNotFound {
			c.JSON(http.StatusNotFound, gin.H{"error": "用户不存在"})
			return
		}
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	recordAdminAction(c, "user.credits.adjust", "user", c.Param("id"), fmt.Sprintf("delta=%d balance=%d note=%s", req.Delta, balance, note))
	c.JSON(http.StatusOK, gin.H{"ok": true, "credits": balance})
}
