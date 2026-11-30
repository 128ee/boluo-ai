package admin

import (
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"net/http"
	"os"
	"strings"
	"time"

	"google-ai-proxy/internal/db"

	"github.com/gin-gonic/gin"
)

// AuthMiddleware accepts expiring database sessions and the legacy static token.
func AuthMiddleware() gin.HandlerFunc {
	return func(c *gin.Context) {
		expected := strings.TrimSpace(os.Getenv("ADMIN_TOKEN"))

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

		if expected != "" && subtle.ConstantTimeCompare([]byte(token), []byte(expected)) == 1 {
			sum := sha256.Sum256([]byte(token))
			c.Set("adminOperatorSource", "admin_console")
			c.Set("adminOperatorID", hex.EncodeToString(sum[:8]))
			c.Set("adminRole", "owner")
			c.Next()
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
		allowed := false
		switch role {
		case "owner":
			allowed = true
		case "admin":
			allowed = !strings.Contains(path, "/admin-users")
		case "operator":
			if path == "/api/admin/auth/logout" {
				allowed = true
			} else if method == http.MethodGet {
				allowed = !strings.Contains(path, "/admin-users") && !strings.Contains(path, "/settings")
			} else {
				allowed = !strings.Contains(path, "/settings") &&
					!strings.Contains(path, "/admin-users") &&
					!strings.Contains(path, "/users/:id/password") &&
					!strings.Contains(path, "/users/:id/credits") &&
					!strings.Contains(path, "/licenses") &&
					!strings.Contains(path, "/payment-orders/:orderNo/query") &&
					!strings.Contains(path, "/payment-orders/reconcile") &&
					!strings.Contains(path, "/test-integration")
			}
		case "viewer":
			allowed = path == "/api/admin/auth/logout" || (method == http.MethodGet && !strings.Contains(path, "/admin-users") && !strings.Contains(path, "/settings"))
		}
		if !allowed {
			c.JSON(http.StatusForbidden, gin.H{"error": "当前管理员角色无权执行此操作"})
			c.Abort()
			return
		}
		c.Next()
	}
}
