package main

import (
	"log"
	"net/http"
	"os"
	"path/filepath"
	"strings"

	"google-ai-proxy/internal/api"
	adminapi "google-ai-proxy/internal/api/admin"
	"google-ai-proxy/internal/auth"
	"google-ai-proxy/internal/config"
	"google-ai-proxy/internal/db"
	"google-ai-proxy/internal/email"
	_ "google-ai-proxy/internal/provider"
	"google-ai-proxy/internal/storage"

	"github.com/gin-contrib/cors"
	"github.com/gin-gonic/gin"
	"github.com/joho/godotenv"
)

func main() {
	// If APP_ENV is set (e.g. "dev"), load .env.{APP_ENV} first.
	var envPaths []string
	if appEnv := os.Getenv("APP_ENV"); appEnv != "" {
		envFile := ".env." + appEnv
		envPaths = append(envPaths,
			filepath.Join(".", envFile),
			filepath.Join("backend", envFile),
		)
	}
	envPaths = append(envPaths,
		filepath.Join(".", ".env"),
		filepath.Join("backend", ".env"),
		"/opt/nanobanana/.env",
		"/etc/google-ai-proxy/.env",
	)

	envLoaded := false
	for _, envPath := range envPaths {
		if err := godotenv.Load(envPath); err == nil {
			log.Printf("loaded .env: %s", envPath)
			envLoaded = true
			break
		}
	}
	if !envLoaded {
		log.Printf("warning: .env not found in standard locations, using process env")
		log.Printf("debug cwd: %s", getCurrentDir())
	}

	auth.InitSecretKey()
	db.InitDB()
	if err := adminapi.BootstrapAdmin(); err != nil {
		log.Printf("warning: admin bootstrap failed: %v", err)
	}
	email.InitEmail()

	if err := storage.InitOSS(); err != nil {
		log.Printf("warning: OSS init failed: %v", err)
	}

	// Background workers.
	api.StartVideoTaskPoller()
	api.StartVerificationCleanup()
	api.StartGenerationCleanup()
	adminapi.StartAlertEvaluator()

	r := gin.Default()
	// Bound every request body so malformed JSON or multipart uploads cannot
	// exhaust process memory before an endpoint-specific validation runs.
	r.Use(func(c *gin.Context) {
		c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 110<<20)
		c.Next()
	})

	corsConfig := cors.DefaultConfig()
	corsOrigins := config.GetCORSOrigins()
	if corsOrigins != "" {
		corsConfig.AllowOrigins = strings.Split(corsOrigins, ",")
	} else {
		corsConfig.AllowOrigins = []string{"http://localhost:5173", "http://localhost:5174"}
	}
	corsConfig.AllowHeaders = []string{"Origin", "Content-Length", "Content-Type", "Authorization", "X-Admin-Token"}
	r.Use(cors.New(corsConfig))

	apiGroup := r.Group("/api")
	{
		// Public
		apiGroup.GET("/pricing", api.GetPricing)
		apiGroup.GET("/models", api.GetModels)
		apiGroup.GET("/video-models", api.GetVideoModels)
		apiGroup.GET("/site-settings", api.GetSiteSettings)

		// Auth
		apiGroup.POST("/auth/send-code", api.SendVerificationCode)
		apiGroup.POST("/auth/register", api.Register)
		apiGroup.POST("/auth/login", api.LoginWithEmail)
		apiGroup.POST("/auth/reset-password", api.ResetPassword)

		// OAuth
		apiGroup.GET("/auth/oauth/linuxdo", api.LinuxDoOAuthURL)
		apiGroup.POST("/auth/oauth/linuxdo/callback", api.LinuxDoOAuthCallback)
		apiGroup.GET("/auth/oauth/wechat", api.WeChatOAuthURL)
		apiGroup.POST("/auth/oauth/wechat/callback", api.WeChatOAuthCallback)

		// Payment callback (public, no auth required)
		apiGroup.GET("/payment/notify/rainbow", api.RainbowEpayNotify)
		apiGroup.POST("/payment/notify/rainbow", api.RainbowEpayNotify)
		apiGroup.GET("/payment/notify/linuxdo", api.LinuxDoCreditNotify)
		apiGroup.GET("/payment/plans", api.GetPaymentPlans)

		// User
		userGroup := apiGroup.Group("/user")
		userGroup.Use(api.UserAuthMiddleware())
		{
			userGroup.GET("/me", api.GetUserMe)
			userGroup.POST("/redeem", api.RedeemKey)
			userGroup.POST("/daily-checkin", api.DailyCheckin)
			userGroup.GET("/invitations", api.GetInvitationRecords)
			userGroup.GET("/credits/transactions", api.GetCreditTransactions)
			userGroup.GET("/notifications", api.ListUserNotifications)
			userGroup.POST("/notifications/read-all", api.MarkAllNotificationsRead)
			userGroup.POST("/notifications/:id/read", api.MarkNotificationRead)
			userGroup.POST("/bind-email", api.BindEmail)
			userGroup.POST("/upload/image", api.UploadImage)
			userGroup.POST("/upload/video", api.UploadVideo)

			// Payment (authenticated)
			userGroup.POST("/payment/create", api.CreatePaymentOrder)
			userGroup.GET("/payment/status/:orderNo", api.GetPaymentStatus)
			userGroup.GET("/payment/orders", api.GetPaymentOrders)
		}

		// Unified generation
		apiGroup.POST("/generate", api.UserAuthMiddleware(), api.UnifiedGenerate)
		apiGroup.POST("/prompt/optimize", api.UserAuthMiddleware(), api.OptimizePrompt)
		apiGroup.POST("/tools/reverse-prompt", api.UserAuthMiddleware(), api.ReversePrompt)

		// Public inspirations
		apiGroup.GET("/inspirations", api.ListPublicInspirations)
		apiGroup.GET("/inspirations/liked", api.UserAuthMiddleware(), api.ListLikedInspirations)
		apiGroup.GET("/inspirations/mine", api.UserAuthMiddleware(), api.ListMyInspirations)
		apiGroup.GET("/inspirations/:shareID", api.GetPublicInspiration)
		apiGroup.GET("/inspirations/:shareID/liked", api.UserAuthMiddleware(), api.GetInspirationLikeStatus)
		apiGroup.POST("/inspirations/:shareID/like", api.UserAuthMiddleware(), api.LikeInspiration)
		apiGroup.DELETE("/inspirations/:shareID/like", api.UserAuthMiddleware(), api.UnlikeInspiration)
		apiGroup.POST("/inspirations/:shareID/remix", api.UserAuthMiddleware(), api.MarkInspirationRemix)
		apiGroup.DELETE("/inspirations/:shareID", api.UserAuthMiddleware(), api.UnshareInspirationByShareID)
		apiGroup.POST("/inspirations/publish", api.UserAuthMiddleware(), api.PublishInspiration)
		apiGroup.GET("/inspiration-tags", api.ListInspirationTags)

		// Generation history
		generationsGroup := apiGroup.Group("/generations")
		generationsGroup.Use(api.UserAuthMiddleware())
		{
			generationsGroup.GET("", api.ListGenerations)
			generationsGroup.GET("/:id", api.GetGeneration)
			generationsGroup.PUT("/:id", api.UpdateGeneration)
			generationsGroup.POST("/:id/share", api.ShareGeneration)
			generationsGroup.DELETE("/:id/share", api.UnshareGeneration)
			generationsGroup.DELETE("/:id", api.DeleteGeneration)
		}

		// Admin moderation
		apiGroup.POST("/admin/auth/login", adminapi.Login)
		adminGroup := apiGroup.Group("/admin")
		adminGroup.Use(adminapi.AuthMiddleware(), adminapi.AuthorizationMiddleware())
		{
			adminGroup.GET("/auth/me", adminapi.CurrentAdmin)
			adminGroup.POST("/auth/logout", adminapi.Logout)
			adminGroup.GET("/admin-users", adminapi.ListAdminAccounts)
			adminGroup.POST("/admin-users", adminapi.CreateAdminAccount)
			adminGroup.PUT("/admin-users/:id", adminapi.UpdateAdminAccount)
			adminGroup.DELETE("/admin-users/:id/sessions", adminapi.RevokeAdminSessions)
			adminGroup.GET("/security", adminapi.ListAdminSecurity)
			adminGroup.DELETE("/security/sessions/:id", adminapi.RevokeAdminSession)
			adminGroup.GET("/alerts", adminapi.ListAlertRules)
			adminGroup.POST("/alerts/evaluate", adminapi.EvaluateAlerts)
			adminGroup.POST("/alerts/rules", adminapi.SaveAlertRule)
			adminGroup.PUT("/alerts/rules/:id", adminapi.SaveAlertRule)
			adminGroup.POST("/alerts/:id/resolve", adminapi.ResolveAlert)
			adminGroup.GET("/data/export", adminapi.ExportData)
			adminGroup.GET("/backups", adminapi.ListBackups)
			adminGroup.POST("/backups", adminapi.CreateDatabaseBackup)
			adminGroup.GET("/backups/:id/download", adminapi.DownloadBackup)
			adminGroup.GET("/task-health", adminapi.TaskHealth)
			adminGroup.POST("/tasks/recover-stale", adminapi.RecoverStaleTasks)
			adminGroup.GET("/dashboard", adminapi.GetDashboard)
			adminGroup.GET("/credit-transactions", adminapi.ListCreditTransactions)
			adminGroup.POST("/test-integration", adminapi.TestIntegration)
			adminGroup.GET("/settings", adminapi.GetSettings)
			adminGroup.PUT("/settings", adminapi.SaveSettings)
			adminGroup.GET("/models", adminapi.GetModelCatalog)
			adminGroup.POST("/models/sync", adminapi.SyncModelCatalog)
			adminGroup.PUT("/models", adminapi.SaveModelCatalog)
			adminGroup.GET("/users", adminapi.ListUsers)
			adminGroup.GET("/users/:id", adminapi.GetUser)
			adminGroup.POST("/users/:id/notes", adminapi.AddUserNote)
			adminGroup.POST("/users/:id/revoke-sessions", adminapi.RevokeUserSessions)
			adminGroup.PUT("/users/:id/status", adminapi.UpdateUserStatus)
			adminGroup.PUT("/users/:id/profile", adminapi.UpdateUserProfile)
			adminGroup.PUT("/users/:id/password", adminapi.ResetUserPassword)
			adminGroup.POST("/users/:id/credits", adminapi.AdjustUserCredits)
			adminGroup.GET("/generations", adminapi.ListGenerations)
			adminGroup.GET("/generations/:id", adminapi.GetGeneration)
			adminGroup.POST("/generations/:id/fail", adminapi.ForceFailGeneration)
			adminGroup.POST("/generations/:id/retry", adminapi.RetryGeneration)
			adminGroup.GET("/payment-orders", adminapi.ListPaymentOrders)
			adminGroup.POST("/payment-orders/reconcile", adminapi.ReconcilePaymentOrders)
			adminGroup.POST("/payment-orders/:orderNo/query", adminapi.QueryPaymentOrder)
			adminGroup.GET("/audit-logs", adminapi.ListAuditLogs)
			adminGroup.GET("/audit-logs/export", adminapi.ExportAuditLogs)
			adminGroup.GET("/licenses", adminapi.ListLicenses)
			adminGroup.POST("/licenses", adminapi.CreateLicenses)
			adminGroup.PUT("/licenses/:id/status", adminapi.UpdateLicenseStatus)
			adminGroup.GET("/notifications", adminapi.ListAdminNotifications)
			adminGroup.POST("/notifications", adminapi.SendAdminNotification)
			adminGroup.GET("/api-logs", adminapi.ListAPILogs)
			adminGroup.GET("/inspirations", adminapi.ListInspirations)
			adminGroup.POST("/inspirations/:id/review", adminapi.ReviewInspiration)
			adminGroup.PUT("/inspirations/:id/content", adminapi.UpdateInspirationContent)
		}
	}

	port := ":" + config.GetPort()
	log.Printf("server listening on %s", port)
	if err := r.Run(port); err != nil {
		log.Printf("server start failed: %v", err)
	}
}

func getCurrentDir() string {
	dir, err := os.Getwd()
	if err != nil {
		return "unknown"
	}
	return dir
}
