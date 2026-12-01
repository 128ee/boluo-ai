package admin

import (
	"encoding/json"
	"net/http"
	"os"
	"strings"

	"github.com/gin-gonic/gin"
	"google-ai-proxy/internal/config"
	"google-ai-proxy/internal/email"
	"google-ai-proxy/internal/storage"
)

type runtimeSettingsRequest struct {
	config.RuntimeSettings
	ClearGoogleKey       bool `json:"clear_google_key"`
	ClearVolcengineKey   bool `json:"clear_volcengine_key"`
	ClearDeepSeekKey     bool `json:"clear_deepseek_key"`
	ClearSub2APIKey      bool `json:"clear_sub2api_key"`
	ClearSub2APIImageKey bool `json:"clear_sub2api_image_api_key"`
	ClearSub2APIVideoKey bool `json:"clear_sub2api_video_api_key"`
	ClearSMTPPassword    bool `json:"clear_smtp_password"`
	ClearOAuthSecret     bool `json:"clear_linuxdo_client_secret"`
	ClearWeChatSecret    bool `json:"clear_wechat_app_secret"`
	ClearCreditKey       bool `json:"clear_linuxdo_credit_key"`
	ClearRainbowKey      bool `json:"clear_rainbow_epay_key"`
	ClearOSSSecret       bool `json:"clear_oss_access_key_secret"`
}

func GetSettings(c *gin.Context) {
	s := config.GetRuntimeSettings()
	if s.PaymentPlansJSON == "" {
		if encoded, err := config.EncodePaymentPlans(config.DefaultPaymentPlans()); err == nil {
			s.PaymentPlansJSON = encoded
		}
	}
	secrets := gin.H{
		"google_api_key":        s.GoogleAPIKey != "" || config.GetGoogleAPIKey() != "",
		"volcengine_api_key":    s.VolcengineAPIKey != "" || config.GetVolcengineAPIKey() != "",
		"deepseek_api_key":      s.DeepSeekAPIKey != "" || config.GetDeepSeekAPIKey() != "",
		"sub2api_api_key":       s.Sub2APIKey != "" || strings.TrimSpace(getenv("SUB2API_API_KEY")) != "",
		"sub2api_image_api_key": config.GetSub2APIImageKey() != "",
		"sub2api_video_api_key": config.GetSub2APIVideoKey() != "",
		"smtp_password":         s.SMTPPassword != "" || getenv("SMTP_PASSWORD") != "",
		"linuxdo_client_secret": s.LinuxDoClientSecret != "" || getenv("LINUXDO_CLIENT_SECRET") != "",
		"wechat_app_secret":     s.WeChatAppSecret != "" || getenv("WECHAT_APP_SECRET") != "",
		"linuxdo_credit_key":    s.LinuxDoCreditKey != "" || getenv("LINUXDO_CREDIT_KEY") != "",
		"rainbow_epay_key":      s.RainbowEpayKey != "" || getenv("RAINBOW_EPAY_KEY") != "",
		"oss_access_key_secret": s.OSSAccessKeySecret != "" || getenv("OSS_ACCESS_KEY_SECRET") != "",
	}
	s.GoogleAPIKey, s.VolcengineAPIKey, s.DeepSeekAPIKey, s.Sub2APIKey = "", "", "", ""
	s.Sub2APIImageKey, s.Sub2APIVideoKey = "", ""
	s.Sub2APIImageBaseURL, s.Sub2APIVideoBaseURL = config.GetSub2APIImageBaseURL(), config.GetSub2APIVideoBaseURL()
	s.SMTPPassword, s.LinuxDoClientSecret, s.WeChatAppSecret, s.LinuxDoCreditKey, s.RainbowEpayKey = "", "", "", "", ""
	s.OSSAccessKeyID, s.OSSAccessKeySecret = "", ""
	c.JSON(http.StatusOK, gin.H{"settings": s, "secrets_set": secrets})
}

func SaveSettings(c *gin.Context) {
	var req runtimeSettingsRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "设置格式无效"})
		return
	}
	current := config.GetRuntimeSettings()
	settings := req.RuntimeSettings
	if req.ClearGoogleKey {
		settings.GoogleAPIKey = ""
	}
	if req.ClearVolcengineKey {
		settings.VolcengineAPIKey = ""
	}
	if req.ClearDeepSeekKey {
		settings.DeepSeekAPIKey = ""
	}
	if req.ClearSub2APIKey {
		settings.Sub2APIKey = ""
	}
	if req.ClearSub2APIImageKey {
		settings.Sub2APIImageKey = ""
	}
	if req.ClearSub2APIVideoKey {
		settings.Sub2APIVideoKey = ""
	}
	if !req.ClearGoogleKey && strings.TrimSpace(settings.GoogleAPIKey) == "" {
		settings.GoogleAPIKey = current.GoogleAPIKey
	}
	if !req.ClearVolcengineKey && strings.TrimSpace(settings.VolcengineAPIKey) == "" {
		settings.VolcengineAPIKey = current.VolcengineAPIKey
	}
	if !req.ClearDeepSeekKey && strings.TrimSpace(settings.DeepSeekAPIKey) == "" {
		settings.DeepSeekAPIKey = current.DeepSeekAPIKey
	}
	if !req.ClearSub2APIKey && strings.TrimSpace(settings.Sub2APIKey) == "" {
		settings.Sub2APIKey = current.Sub2APIKey
	}
	if !req.ClearSub2APIImageKey && strings.TrimSpace(settings.Sub2APIImageKey) == "" {
		settings.Sub2APIImageKey = current.Sub2APIImageKey
	}
	if !req.ClearSub2APIVideoKey && strings.TrimSpace(settings.Sub2APIVideoKey) == "" {
		settings.Sub2APIVideoKey = current.Sub2APIVideoKey
	}
	if req.ClearSMTPPassword {
		settings.SMTPPassword = ""
	} else if strings.TrimSpace(settings.SMTPPassword) == "" {
		settings.SMTPPassword = current.SMTPPassword
	}
	if req.ClearOAuthSecret {
		settings.LinuxDoClientSecret = ""
	} else if strings.TrimSpace(settings.LinuxDoClientSecret) == "" {
		settings.LinuxDoClientSecret = current.LinuxDoClientSecret
	}
	if req.ClearWeChatSecret {
		settings.WeChatAppSecret = ""
	} else if strings.TrimSpace(settings.WeChatAppSecret) == "" {
		settings.WeChatAppSecret = current.WeChatAppSecret
	}
	if req.ClearCreditKey {
		settings.LinuxDoCreditKey = ""
	} else if strings.TrimSpace(settings.LinuxDoCreditKey) == "" {
		settings.LinuxDoCreditKey = current.LinuxDoCreditKey
	}
	if req.ClearRainbowKey {
		settings.RainbowEpayKey = ""
	} else if strings.TrimSpace(settings.RainbowEpayKey) == "" {
		settings.RainbowEpayKey = current.RainbowEpayKey
	}
	if req.ClearOSSSecret {
		settings.OSSAccessKeySecret = ""
	} else if strings.TrimSpace(settings.OSSAccessKeySecret) == "" {
		settings.OSSAccessKeySecret = current.OSSAccessKeySecret
	}
	if strings.TrimSpace(settings.OSSAccessKeyID) == "" {
		settings.OSSAccessKeyID = current.OSSAccessKeyID
	}
	if strings.TrimSpace(settings.FooterLinksJSON) != "" {
		var links []map[string]string
		if err := json.Unmarshal([]byte(settings.FooterLinksJSON), &links); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "页脚链接 JSON 格式无效"})
			return
		}
		for _, link := range links {
			if strings.TrimSpace(link["label"]) == "" || strings.TrimSpace(link["url"]) == "" {
				c.JSON(http.StatusBadRequest, gin.H{"error": "页脚链接必须包含 label 和 url"})
				return
			}
		}
	}
	if err := config.ValidateRuntimeSettings(settings); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	if err := config.SaveRuntimeSettings(settings); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "保存配置失败"})
		return
	}
	email.InitEmail()
	if err := storage.InitOSS(); err != nil {
		// OSS is optional, so retain the saved settings even when validation against the provider is unavailable.
		_ = err
	}
	recordAdminAction(c, "settings.update", "settings", "runtime", "更新运行时设置")
	c.JSON(http.StatusOK, gin.H{"ok": true})
}

func getenv(name string) string { return strings.TrimSpace(os.Getenv(name)) }
