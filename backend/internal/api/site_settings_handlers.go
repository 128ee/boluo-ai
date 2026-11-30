package api

import (
	"encoding/json"
	"net/http"

	"github.com/gin-gonic/gin"
	"google-ai-proxy/internal/config"
)

func GetSiteSettings(c *gin.Context) {
	s := config.GetRuntimeSettings()
	links := []map[string]string{}
	if s.FooterLinksJSON != "" {
		_ = json.Unmarshal([]byte(s.FooterLinksJSON), &links)
	}
	c.JSON(http.StatusOK, gin.H{"title": s.SiteTitle, "description": s.SiteDescription, "keywords": s.SiteKeywords, "author": s.SiteAuthor, "og_image": s.SiteOGImage, "footer_html": s.FooterHTML, "footer_links": links, "linuxdo_oauth_enabled": s.LinuxDoOAuthEnabled, "wechat_oauth_enabled": s.WeChatOAuthEnabled})
}
