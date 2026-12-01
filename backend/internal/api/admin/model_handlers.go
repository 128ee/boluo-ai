package admin

import (
	"encoding/json"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
	"google-ai-proxy/internal/config"
	"google-ai-proxy/internal/provider"
)

func GetModelCatalog(c *gin.Context) {
	c.JSON(http.StatusOK, gin.H{"models": config.GetModelCatalog()})
}

func SyncModelCatalog(c *gin.Context) {
	models, err := provider.FetchSub2APIModels()
	if err != nil {
		c.JSON(http.StatusBadGateway, gin.H{"error": err.Error()})
		return
	}
	current := config.GetModelCatalog()
	byID := make(map[string]config.ModelConfig, len(current))
	for _, model := range current {
		byID[model.ID] = model
	}
	for i := range models {
		if saved, ok := byID[models[i].ID]; ok {
			models[i].Name = saved.Name
			models[i].Modalities = saved.Modalities
			models[i].Enabled = saved.Enabled
			models[i].CustomerModalities = saved.CustomerModalities
			models[i].ImagePrices = saved.ImagePrices
			models[i].VideoCreditsPerSec = saved.VideoCreditsPerSec
			models[i].ChatInputPer1K = saved.ChatInputPer1K
			models[i].ChatOutputPer1K = saved.ChatOutputPer1K
		}
	}
	encoded, _ := json.Marshal(models)
	settings := config.GetRuntimeSettings()
	settings.ModelCatalogJSON = string(encoded)
	if err := config.SaveRuntimeSettings(settings); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "保存模型清单失败"})
		return
	}
	recordAdminAction(c, "models.sync", "settings", "model_catalog", "同步 Sub2API 模型清单")
	c.JSON(http.StatusOK, gin.H{"models": models})
}

func SaveModelCatalog(c *gin.Context) {
	var req struct {
		Models []config.ModelConfig `json:"models"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "模型清单格式无效"})
		return
	}
	encoded, err := json.Marshal(req.Models)
	validationErr := error(nil)
	if err == nil {
		validationErr = config.ValidateModelCatalog(string(encoded))
	}
	if err != nil || validationErr != nil {
		message := "模型清单格式无效"
		if err != nil {
			message = err.Error()
		} else {
			message = validationErr.Error()
		}
		c.JSON(http.StatusBadRequest, gin.H{"error": message})
		return
	}
	settings := config.GetRuntimeSettings()
	settings.ModelCatalogJSON = strings.TrimSpace(string(encoded))
	if err := config.SaveRuntimeSettings(settings); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "保存模型清单失败"})
		return
	}
	recordAdminAction(c, "models.update", "settings", "model_catalog", "更新模型与定价")
	c.JSON(http.StatusOK, gin.H{"ok": true})
}
