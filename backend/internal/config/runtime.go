package config

import (
	"encoding/json"
	"errors"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
)

type RuntimeSettings struct {
	RegistrationEnabled        bool   `json:"registration_enabled"`
	EmailPasswordLoginEnabled  bool   `json:"email_password_login_enabled"`
	EmailCodeLoginEnabled      bool   `json:"email_code_login_enabled"`
	RegistrationGiftCredits    int    `json:"registration_gift_credits"`
	InvitationRewardCredits    int    `json:"invitation_reward_credits"`
	InvitationRewardLimit      int    `json:"invitation_reward_limit"`
	GoogleAPIKey               string `json:"google_api_key,omitempty"`
	GoogleBaseURL              string `json:"google_base_url,omitempty"`
	VolcengineAPIKey           string `json:"volcengine_api_key,omitempty"`
	VolcengineBaseURL          string `json:"volcengine_base_url,omitempty"`
	DeepSeekAPIKey             string `json:"deepseek_api_key,omitempty"`
	DeepSeekBaseURL            string `json:"deepseek_base_url,omitempty"`
	DeepSeekModel              string `json:"deepseek_model,omitempty"`
	PromptOptimizeCredits      int    `json:"prompt_optimize_credits"`
	Sub2APIEnabled             bool   `json:"sub2api_enabled"`
	Sub2APIBaseURL             string `json:"sub2api_base_url,omitempty"`
	Sub2APIKey                 string `json:"sub2api_api_key,omitempty"`
	Sub2APIImageBaseURL        string `json:"sub2api_image_base_url,omitempty"`
	Sub2APIImageKey            string `json:"sub2api_image_api_key,omitempty"`
	Sub2APIVideoBaseURL        string `json:"sub2api_video_base_url,omitempty"`
	Sub2APIVideoKey            string `json:"sub2api_video_api_key,omitempty"`
	Sub2APIImageModel          string `json:"sub2api_image_model,omitempty"`
	Sub2APIImageEndpoint       string `json:"sub2api_image_endpoint,omitempty"`
	Sub2APIVideoModel          string `json:"sub2api_video_model,omitempty"`
	Sub2APIVideoEndpoint       string `json:"sub2api_video_endpoint,omitempty"`
	Sub2APIVideoStatusEndpoint string `json:"sub2api_video_status_endpoint,omitempty"`
	SiteTitle                  string `json:"site_title,omitempty"`
	SiteDescription            string `json:"site_description,omitempty"`
	SiteKeywords               string `json:"site_keywords,omitempty"`
	SiteAuthor                 string `json:"site_author,omitempty"`
	SiteOGImage                string `json:"site_og_image,omitempty"`
	FooterHTML                 string `json:"footer_html,omitempty"`
	FooterLinksJSON            string `json:"footer_links_json,omitempty"`
	SMTPHost                   string `json:"smtp_host,omitempty"`
	SMTPPort                   string `json:"smtp_port,omitempty"`
	SMTPUser                   string `json:"smtp_user,omitempty"`
	SMTPPassword               string `json:"smtp_password,omitempty"`
	SMTPFromEmail              string `json:"smtp_from_email,omitempty"`
	SMTPFromName               string `json:"smtp_from_name,omitempty"`
	LinuxDoClientID            string `json:"linuxdo_client_id,omitempty"`
	LinuxDoClientSecret        string `json:"linuxdo_client_secret,omitempty"`
	LinuxDoOAuthEnabled        bool   `json:"linuxdo_oauth_enabled"`
	OAuthRedirectURL           string `json:"oauth_redirect_url,omitempty"`
	WeChatOAuthEnabled         bool   `json:"wechat_oauth_enabled"`
	WeChatAppID                string `json:"wechat_app_id,omitempty"`
	WeChatAppSecret            string `json:"wechat_app_secret,omitempty"`
	WeChatOAuthRedirectURL     string `json:"wechat_oauth_redirect_url,omitempty"`
	LinuxDoCreditPID           string `json:"linuxdo_credit_pid,omitempty"`
	LinuxDoCreditKey           string `json:"linuxdo_credit_key,omitempty"`
	LinuxDoCreditNotifyURL     string `json:"linuxdo_credit_notify_url,omitempty"`
	LinuxDoCreditReturnURL     string `json:"linuxdo_credit_return_url,omitempty"`
	LinuxDoCreditEnabled       bool   `json:"linuxdo_credit_enabled"`
	OSSEndpoint                string `json:"oss_endpoint,omitempty"`
	OSSRegion                  string `json:"oss_region,omitempty"`
	OSSBucketName              string `json:"oss_bucket_name,omitempty"`
	OSSAccessKeyID             string `json:"oss_access_key_id,omitempty"`
	OSSAccessKeySecret         string `json:"oss_access_key_secret,omitempty"`
	OSSPublicDomain            string `json:"oss_public_domain,omitempty"`
	RainbowEpayEnabled         bool   `json:"rainbow_epay_enabled"`
	RainbowEpayBaseURL         string `json:"rainbow_epay_base_url,omitempty"`
	RainbowEpayPID             string `json:"rainbow_epay_pid,omitempty"`
	RainbowEpayKey             string `json:"rainbow_epay_key,omitempty"`
	RainbowEpayNotifyURL       string `json:"rainbow_epay_notify_url,omitempty"`
	RainbowEpayReturnURL       string `json:"rainbow_epay_return_url,omitempty"`
	RainbowEpayPayType         string `json:"rainbow_epay_pay_type,omitempty"`
	PaymentPlansJSON           string `json:"payment_plans_json,omitempty"`
	ImagePricingJSON           string `json:"image_pricing_json,omitempty"`
	ModelCatalogJSON           string `json:"model_catalog_json,omitempty"`
}

var runtimeSettingsMu sync.RWMutex

func defaultRuntimeSettings() RuntimeSettings {
	return RuntimeSettings{
		RegistrationEnabled:       true,
		EmailPasswordLoginEnabled: true,
		EmailCodeLoginEnabled:     true,
		RegistrationGiftCredits:   10,
		InvitationRewardCredits:   10,
		InvitationRewardLimit:     500,
		PromptOptimizeCredits:     -1,
		RainbowEpayPayType:        "alipay",
	}
}

func runtimeSettingsPath() string {
	if path := strings.TrimSpace(os.Getenv("RUNTIME_CONFIG_PATH")); path != "" {
		return path
	}
	if _, err := os.Stat("/opt/xiaoye-ai/backend"); err == nil {
		return "/opt/xiaoye-ai/backend/.runtime-config.json"
	}
	return filepath.Join(".", ".runtime-config.json")
}

func GetRuntimeSettings() RuntimeSettings {
	runtimeSettingsMu.RLock()
	defer runtimeSettingsMu.RUnlock()
	data, err := os.ReadFile(runtimeSettingsPath())
	if err != nil {
		return defaultRuntimeSettings()
	}
	var settings RuntimeSettings
	if json.Unmarshal(data, &settings) != nil {
		return defaultRuntimeSettings()
	}
	var fields map[string]json.RawMessage
	if json.Unmarshal(data, &fields) == nil {
		if _, ok := fields["registration_enabled"]; !ok {
			settings.RegistrationEnabled = true
		}
		if _, ok := fields["email_password_login_enabled"]; !ok {
			settings.EmailPasswordLoginEnabled = true
		}
		if _, ok := fields["email_code_login_enabled"]; !ok {
			settings.EmailCodeLoginEnabled = true
		}
		if _, ok := fields["registration_gift_credits"]; !ok {
			settings.RegistrationGiftCredits = 10
		}
		if _, ok := fields["invitation_reward_credits"]; !ok {
			settings.InvitationRewardCredits = 10
		}
		if _, ok := fields["invitation_reward_limit"]; !ok {
			settings.InvitationRewardLimit = 500
		}
	}
	return settings
}

func SaveRuntimeSettings(settings RuntimeSettings) error {
	data, err := json.MarshalIndent(settings, "", "  ")
	if err != nil {
		return err
	}
	path := runtimeSettingsPath()
	runtimeSettingsMu.Lock()
	defer runtimeSettingsMu.Unlock()
	if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), ".runtime-config-*.tmp")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	defer os.Remove(tmpName)
	if err := tmp.Chmod(0o600); err != nil {
		tmp.Close()
		return err
	}
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmpName, path)
}

func ValidateRuntimeSettings(settings RuntimeSettings) error {
	if err := ValidateModelCatalog(settings.ModelCatalogJSON); err != nil {
		return err
	}
	if settings.RegistrationGiftCredits < 0 || settings.InvitationRewardCredits < 0 || settings.InvitationRewardLimit < 0 {
		return errors.New("注册和邀请奖励不能为负数")
	}
	if settings.RegistrationGiftCredits > 1000000 || settings.InvitationRewardCredits > 1000000 || settings.InvitationRewardLimit > 100000000 {
		return errors.New("注册和邀请奖励数值过大")
	}
	if settings.Sub2APIEnabled {
		imageURL := firstNonEmpty(settings.Sub2APIImageBaseURL, settings.Sub2APIBaseURL, os.Getenv("SUB2API_IMAGE_BASE_URL"), os.Getenv("SUB2API_BASE_URL"))
		imageKey := firstNonEmpty(settings.Sub2APIImageKey, settings.Sub2APIKey, os.Getenv("SUB2API_IMAGE_API_KEY"), os.Getenv("SUB2API_API_KEY"))
		videoURL := firstNonEmpty(settings.Sub2APIVideoBaseURL, settings.Sub2APIBaseURL, os.Getenv("SUB2API_VIDEO_BASE_URL"), os.Getenv("SUB2API_BASE_URL"))
		videoKey := firstNonEmpty(settings.Sub2APIVideoKey, settings.Sub2APIKey, os.Getenv("SUB2API_VIDEO_API_KEY"), os.Getenv("SUB2API_API_KEY"))
		if (imageURL == "" || imageKey == "") && (videoURL == "" || videoKey == "") {
			return errors.New("至少需要填写完整的 Sub2API 图片或视频 Base URL 与 API Key")
		}
		if (imageURL == "") != (imageKey == "") || (videoURL == "") != (videoKey == "") {
			return errors.New("Sub2API 图片和视频通道必须分别填写 Base URL 与 API Key")
		}
	}
	if settings.WeChatOAuthEnabled {
		if strings.TrimSpace(settings.WeChatAppID) == "" && strings.TrimSpace(os.Getenv("WECHAT_APP_ID")) == "" {
			return errors.New("微信登录启用时必须填写 AppID")
		}
		if strings.TrimSpace(settings.WeChatAppSecret) == "" && strings.TrimSpace(os.Getenv("WECHAT_APP_SECRET")) == "" {
			return errors.New("微信登录启用时必须填写 AppSecret")
		}
		redirectURL := strings.TrimSpace(settings.WeChatOAuthRedirectURL)
		if redirectURL == "" {
			redirectURL = strings.TrimSpace(settings.OAuthRedirectURL)
		}
		if redirectURL == "" && strings.TrimSpace(os.Getenv("WECHAT_OAUTH_REDIRECT_URL")) == "" && strings.TrimSpace(os.Getenv("OAUTH_REDIRECT_URL")) == "" {
			return errors.New("微信登录启用时必须填写 OAuth 回调地址")
		}
	}
	if settings.RainbowEpayEnabled {
		if strings.TrimSpace(settings.RainbowEpayBaseURL) == "" || strings.TrimSpace(settings.RainbowEpayPID) == "" {
			return errors.New("彩虹易支付启用时必须填写网关地址和商户 PID")
		}
		if strings.TrimSpace(settings.RainbowEpayKey) == "" && strings.TrimSpace(os.Getenv("RAINBOW_EPAY_KEY")) == "" {
			return errors.New("彩虹易支付启用时必须填写商户密钥")
		}
	}
	if settings.PaymentPlansJSON != "" {
		var plans []PaymentPlan
		if err := json.Unmarshal([]byte(settings.PaymentPlansJSON), &plans); err != nil || len(plans) == 0 {
			return errors.New("支付套餐 JSON 格式无效")
		}
		seen := map[string]bool{}
		for _, plan := range plans {
			if strings.TrimSpace(plan.Key) == "" || len(plan.Key) > 50 || strings.TrimSpace(plan.Name) == "" || len(plan.Name) > 50 || strings.TrimSpace(plan.Amount) == "" || len(plan.Amount) > 20 || plan.Diamonds <= 0 || plan.Diamonds > 100000000 || seen[plan.Key] {
				return errors.New("支付套餐必须包含唯一 key、名称、金额和正数钻石")
			}
			amount, err := strconv.ParseFloat(plan.Amount, 64)
			if err != nil || math.IsNaN(amount) || math.IsInf(amount, 0) || amount <= 0 || math.Abs(amount*100-math.Round(amount*100)) > 0.000001 {
				return errors.New("支付套餐金额必须为正数且最多包含两位小数")
			}
			seen[plan.Key] = true
		}
	}
	if settings.ImagePricingJSON != "" {
		var pricing map[string]map[string]int
		if err := json.Unmarshal([]byte(settings.ImagePricingJSON), &pricing); err != nil || len(pricing) == 0 {
			return errors.New("图片计费 JSON 格式无效")
		}
		for model, sizes := range pricing {
			if strings.TrimSpace(model) == "" || len(model) > 100 || len(sizes) == 0 {
				return errors.New("图片计费必须包含模型和至少一个尺寸")
			}
			for size, credits := range sizes {
				if strings.TrimSpace(size) == "" || len(size) > 30 || credits <= 0 || credits > 100000000 {
					return errors.New("图片计费尺寸和钻石必须为有效正数")
				}
			}
		}
	}
	if settings.SMTPPort != "" {
		if _, err := strconv.Atoi(settings.SMTPPort); err != nil {
			return errors.New("SMTP 端口必须为数字")
		}
	}
	return nil
}

func firstNonEmpty(values ...string) string {
	for _, value := range values {
		if value = strings.TrimSpace(value); value != "" {
			return value
		}
	}
	return ""
}
