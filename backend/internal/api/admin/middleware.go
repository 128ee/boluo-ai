package admin

import (
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"strings"
	"time"

	"google-ai-proxy/internal/db"

	"github.com/gin-gonic/gin"
)

// AuthMiddleware accepts only expiring, revocable database sessions.
func AuthMiddleware() gin.HandlerFunc {
	return func(c *gin.Context) {
		token := strings.TrimSpace(c.GetHeader("X-Admin-Token"))
		if token == "" {
			authHeader := strings.TrimSpace(c.GetHeader("Authorization"))
			if strings.HasPrefix(strings.ToLower(authHeader), "bearer ") {
				token = strings.TrimSpace(authHeader[7:])
			}
		}
		if token == "" {
			c.JSON(http.StatusUnauthorized, gin.H{"error": "missing admin token"})
			c.Abort()
			return
		}

		sum := sha256.Sum256([]byte(token))
		var session db.AdminSession
		if err := db.DB.Where("token_hash = ? AND revoked_at IS NULL AND expires_at > ?", hex.EncodeToString(sum[:]), time.Now()).First(&session).Error; err != nil {
			c.JSON(http.StatusUnauthorized, gin.H{"error": "管理会话无效或已过期"})
			c.Abort()
			return
		}
		var user db.AdminUser
		if err := db.DB.First(&user, session.AdminID).Error; err != nil || user.Status != "active" {
			c.JSON(http.StatusUnauthorized, gin.H{"error": "管理员账号不可用"})
			c.Abort()
			return
		}
		c.Set("adminSessionID", session.ID)
		c.Set("adminID", user.ID)
		c.Set("adminUsername", user.Username)
		c.Set("adminRole", user.Role)
		c.Set("adminOperatorSource", "admin_console")
		c.Set("adminOperatorID", "admin:"+user.Username)
		c.Next()
	}
}

// AuthorizationMiddleware applies role rules after AuthMiddleware resolves the account.
func AuthorizationMiddleware() gin.HandlerFunc {
	return func(c *gin.Context) {
		role := c.GetString("adminRole")
		path := c.FullPath()
		method := c.Request.Method
		allowed := path == "/api/admin/auth/logout"
		if role == "owner" {
			allowed = true
		} else if role == "admin" {
			allowed = allowed || !strings.Contains(path, "/admin-users")
		} else if role == "operator" {
			allowed = allowed || operatorRouteAllowed(path, method)
		} else if role == "viewer" && method == http.MethodGet {
			allowed = !strings.Contains(path, "/admin-users") &&
				!strings.Contains(path, "/settings") &&
				path != "/api/admin/data/export" &&
				path != "/api/admin/security" &&
				!strings.HasPrefix(path, "/api/admin/backups") &&
				path != "/api/admin/task-health"
		}
		if !allowed {
			c.JSON(http.StatusForbidden, gin.H{"error": "当前管理员角色无权执行此操作"})
			c.Abort()
			return
		}
		c.Next()
	}
}

func operatorRouteAllowed(path, method string) bool {
	if method == http.MethodGet {
		return !strings.Contains(path, "/admin-users") &&
			!strings.Contains(path, "/settings") &&
			path != "/api/admin/data/export" &&
			path != "/api/admin/security" &&
			!strings.HasPrefix(path, "/api/admin/backups")
	}
	return path == "/api/admin/users/:id/notes" ||
		path == "/api/admin/users/:id/revoke-sessions" ||
		path == "/api/admin/generations/:id/fail" ||
		path == "/api/admin/generations/:id/retry" ||
		path == "/api/admin/alerts/evaluate" ||
		path == "/api/admin/alerts/:id/resolve" ||
		path == "/api/admin/tasks/recover-stale" ||
		path == "/api/admin/inspirations/:id/review" ||
		path == "/api/admin/inspirations/:id/content"
}
