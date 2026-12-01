package config

import (
	"os"
	"strconv"
	"strings"
)

// GetPromptOptimizeCredits 获取提示词优化扣费钻石数。
func GetPromptOptimizeCredits() int {
	if value := GetRuntimeSettings().PromptOptimizeCredits; value >= 0 {
		return value
	}
	value := os.Getenv("PROMPT_OPTIMIZE_CREDITS")
	if value == "" {
		return 1
	}

	parsed, err := strconv.Atoi(value)
	if err != nil || parsed < 0 {
		return 1
	}
	return parsed
}

func getConfiguredString(value, envName string) string {
	if value = strings.TrimSpace(value); value != "" {
		return value
	}
	return strings.TrimSpace(os.Getenv(envName))
}

func GetGoogleAPIKey() string {
	return getConfiguredString(GetRuntimeSettings().GoogleAPIKey, "GOOGLE_API_KEY")
}
func GetGoogleBaseURL() string {
	return configuredBaseURL(GetRuntimeSettings().GoogleBaseURL, "GOOGLE_BASE_URL", "https://generativelanguage.googleapis.com/v1beta")
}
func GetVolcengineAPIKey() string {
	return getConfiguredString(GetRuntimeSettings().VolcengineAPIKey, "ARK_API_KEY")
}
func GetVolcengineBaseURL() string {
	return configuredBaseURL(GetRuntimeSettings().VolcengineBaseURL, "ARK_BASE_URL", "https://ark.cn-beijing.volces.com/api/v3")
}
func GetDeepSeekAPIKey() string {
	return getConfiguredString(GetRuntimeSettings().DeepSeekAPIKey, "DEEPSEEK_API_KEY")
}
func GetDeepSeekBaseURL() string {
	return configuredBaseURL(GetRuntimeSettings().DeepSeekBaseURL, "DEEPSEEK_BASE_URL", "https://api.deepseek.com")
}
func GetDeepSeekModel() string {
	return defaultString(getConfiguredString(GetRuntimeSettings().DeepSeekModel, "DEEPSEEK_MODEL"), "deepseek-chat")
}

func IsSub2APIEnabled() bool { return GetRuntimeSettings().Sub2APIEnabled }
func GetSub2APIKey() string {
	return getConfiguredString(GetRuntimeSettings().Sub2APIKey, "SUB2API_API_KEY")
}
func GetSub2APIBaseURL() string {
	return configuredBaseURL(GetRuntimeSettings().Sub2APIBaseURL, "SUB2API_BASE_URL", "")
}
func GetSub2APIImageModel() string {
	return defaultString(strings.TrimSpace(GetRuntimeSettings().Sub2APIImageModel), "")
}
func GetSub2APIImageEndpoint() string {
	return defaultString(strings.TrimSpace(GetRuntimeSettings().Sub2APIImageEndpoint), "/v1/images/generations")
}
func GetSub2APIVideoModel() string {
	return defaultString(strings.TrimSpace(GetRuntimeSettings().Sub2APIVideoModel), "")
}
func GetSub2APIVideoEndpoint() string {
	return defaultString(strings.TrimSpace(GetRuntimeSettings().Sub2APIVideoEndpoint), "/v1/videos")
}
func GetSub2APIVideoStatusEndpoint() string {
	return defaultString(strings.TrimSpace(GetRuntimeSettings().Sub2APIVideoStatusEndpoint), "/v1/videos/{id}")
}

func GetSub2APIImageBaseURL() string {
	settings := GetRuntimeSettings()
	value := getConfiguredString(settings.Sub2APIImageBaseURL, "SUB2API_IMAGE_BASE_URL")
	if value == "" {
		value = getConfiguredString(settings.Sub2APIBaseURL, "SUB2API_BASE_URL")
	}
	return strings.TrimRight(value, "/")
}

func GetSub2APIImageKey() string {
	settings := GetRuntimeSettings()
	value := getConfiguredString(settings.Sub2APIImageKey, "SUB2API_IMAGE_API_KEY")
	if value == "" {
		value = getConfiguredString(settings.Sub2APIKey, "SUB2API_API_KEY")
	}
	return value
}

func GetSub2APIVideoBaseURL() string {
	settings := GetRuntimeSettings()
	value := getConfiguredString(settings.Sub2APIVideoBaseURL, "SUB2API_VIDEO_BASE_URL")
	if value == "" {
		value = getConfiguredString(settings.Sub2APIBaseURL, "SUB2API_BASE_URL")
	}
	return strings.TrimRight(value, "/")
}

func GetSub2APIVideoKey() string {
	settings := GetRuntimeSettings()
	value := getConfiguredString(settings.Sub2APIVideoKey, "SUB2API_VIDEO_API_KEY")
	if value == "" {
		value = getConfiguredString(settings.Sub2APIKey, "SUB2API_API_KEY")
	}
	return value
}

func configuredBaseURL(value, envName, fallback string) string {
	return strings.TrimRight(defaultString(getConfiguredString(value, envName), fallback), "/")
}

func defaultString(value, fallback string) string {
	if value == "" {
		return fallback
	}
	return value
}

// GetJWTSecret 获取 JWT 密钥。
func GetJWTSecret() string {
	return os.Getenv("JWT_SECRET")
}

// GetLinuxDoClientID 获取 Linux.do OAuth Client ID。
func GetLinuxDoClientID() string {
	return getConfiguredString(GetRuntimeSettings().LinuxDoClientID, "LINUXDO_CLIENT_ID")
}

// GetLinuxDoClientSecret 获取 Linux.do OAuth Client Secret。
func GetLinuxDoClientSecret() string {
	return getConfiguredString(GetRuntimeSettings().LinuxDoClientSecret, "LINUXDO_CLIENT_SECRET")
}

// GetOAuthRedirectURL 获取 OAuth 回调地址。
func GetOAuthRedirectURL() string {
	return getConfiguredString(GetRuntimeSettings().OAuthRedirectURL, "OAUTH_REDIRECT_URL")
}

func IsWeChatOAuthEnabled() bool { return GetRuntimeSettings().WeChatOAuthEnabled }
func GetWeChatAppID() string {
	return getConfiguredString(GetRuntimeSettings().WeChatAppID, "WECHAT_APP_ID")
}
func GetWeChatAppSecret() string {
	return getConfiguredString(GetRuntimeSettings().WeChatAppSecret, "WECHAT_APP_SECRET")
}
func GetWeChatOAuthRedirectURL() string {
	return defaultString(getConfiguredString(GetRuntimeSettings().WeChatOAuthRedirectURL, "WECHAT_OAUTH_REDIRECT_URL"), GetOAuthRedirectURL())
}

// GetLinuxDoCreditPID 获取 Linux.do Credit 商户 ID。
func GetLinuxDoCreditPID() string {
	return getConfiguredString(GetRuntimeSettings().LinuxDoCreditPID, "LINUXDO_CREDIT_PID")
}

// GetLinuxDoCreditKey 获取 Linux.do Credit 商户密钥。
func GetLinuxDoCreditKey() string {
	return getConfiguredString(GetRuntimeSettings().LinuxDoCreditKey, "LINUXDO_CREDIT_KEY")
}

// GetLinuxDoCreditNotifyURL 获取 Linux.do Credit 回调地址。
func GetLinuxDoCreditNotifyURL() string {
	return getConfiguredString(GetRuntimeSettings().LinuxDoCreditNotifyURL, "LINUXDO_CREDIT_NOTIFY_URL")
}

// GetLinuxDoCreditReturnURL 获取 Linux.do Credit 支付完成跳转地址。
func GetLinuxDoCreditReturnURL() string {
	return getConfiguredString(GetRuntimeSettings().LinuxDoCreditReturnURL, "LINUXDO_CREDIT_RETURN_URL")
}

func IsRainbowEpayEnabled() bool { return GetRuntimeSettings().RainbowEpayEnabled }
func GetRainbowEpayBaseURL() string {
	return strings.TrimRight(getConfiguredString(GetRuntimeSettings().RainbowEpayBaseURL, "RAINBOW_EPAY_BASE_URL"), "/")
}
func GetRainbowEpayPID() string {
	return getConfiguredString(GetRuntimeSettings().RainbowEpayPID, "RAINBOW_EPAY_PID")
}
func GetRainbowEpayKey() string {
	return getConfiguredString(GetRuntimeSettings().RainbowEpayKey, "RAINBOW_EPAY_KEY")
}
func GetRainbowEpayNotifyURL() string {
	return getConfiguredString(GetRuntimeSettings().RainbowEpayNotifyURL, "RAINBOW_EPAY_NOTIFY_URL")
}
func GetRainbowEpayReturnURL() string {
	return getConfiguredString(GetRuntimeSettings().RainbowEpayReturnURL, "RAINBOW_EPAY_RETURN_URL")
}
func GetRainbowEpayPayType() string {
	return defaultString(strings.TrimSpace(getConfiguredString(GetRuntimeSettings().RainbowEpayPayType, "RAINBOW_EPAY_PAY_TYPE")), "alipay")
}

func GetSMTPHost() string {
	return defaultString(getConfiguredString(GetRuntimeSettings().SMTPHost, "SMTP_HOST"), "smtp.qq.com")
}
func GetSMTPPort() string {
	return defaultString(getConfiguredString(GetRuntimeSettings().SMTPPort, "SMTP_PORT"), "587")
}
func GetSMTPUser() string { return getConfiguredString(GetRuntimeSettings().SMTPUser, "SMTP_USER") }
func GetSMTPPassword() string {
	return getConfiguredString(GetRuntimeSettings().SMTPPassword, "SMTP_PASSWORD")
}
func GetSMTPFromEmail() string {
	return defaultString(getConfiguredString(GetRuntimeSettings().SMTPFromEmail, "SMTP_FROM_EMAIL"), GetSMTPUser())
}
func GetSMTPFromName() string {
	return defaultString(getConfiguredString(GetRuntimeSettings().SMTPFromName, "SMTP_FROM_NAME"), "菠萝 AI")
}
func GetOSSEndpoint() string {
	return getConfiguredString(GetRuntimeSettings().OSSEndpoint, "OSS_ENDPOINT")
}
func GetOSSRegion() string { return getConfiguredString(GetRuntimeSettings().OSSRegion, "OSS_REGION") }
func GetOSSBucketName() string {
	return getConfiguredString(GetRuntimeSettings().OSSBucketName, "OSS_BUCKET_NAME")
}
func GetOSSAccessKeyID() string {
	return getConfiguredString(GetRuntimeSettings().OSSAccessKeyID, "OSS_ACCESS_KEY_ID")
}
func GetOSSAccessKeySecret() string {
	return getConfiguredString(GetRuntimeSettings().OSSAccessKeySecret, "OSS_ACCESS_KEY_SECRET")
}
func GetOSSPublicDomain() string {
	return getConfiguredString(GetRuntimeSettings().OSSPublicDomain, "OSS_PUBLIC_DOMAIN")
}

// GetAppEnv 获取应用运行环境。
func GetAppEnv() string {
	return os.Getenv("APP_ENV")
}

// GetCORSOrigins 获取 CORS 白名单来源。
func GetCORSOrigins() string {
	return os.Getenv("CORS_ORIGINS")
}

// GetPort 获取服务端口。
func GetPort() string {
	port := os.Getenv("PORT")
	if port == "" {
		port = "8092"
	}
	return port
}
