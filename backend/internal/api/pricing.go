package api

import (
	"encoding/json"
	"net/http"
	"sort"

	"google-ai-proxy/internal/config"
	"google-ai-proxy/internal/provider"

	"github.com/gin-gonic/gin"
)

// Model IDs
const (
	ModelNanobanana  = "gemini-3-pro-image-preview"
	ModelNanobanana2 = "gemini-3.1-flash-image-preview"
	ModelSeedream45  = "doubao-seedream-4-5"
	ModelSeedance15  = "doubao-seedance-1-5-pro-251215"
	ModelVeo31       = "veo-3.1-generate-preview"
)

var ModelDisplayNames = map[string]string{
	ModelNanobanana:  "🍌 Nanobanana Pro",
	ModelNanobanana2: "🍌 Nanobanana 2",
	ModelSeedream45:  "Seedream-4.5",
	ModelSeedance15:  "Seedance-1.5",
	ModelVeo31:       "Veo 3.1",
}

func GetModelDisplayName(model string) string {
	if name, ok := ModelDisplayNames[model]; ok {
		return name
	}
	return model
}

// ImagePricingConfig image generation pricing
// 1 CNY = 10 credits
var ImagePricingConfig = map[string]map[string]int{
	ModelNanobanana: {
		"1K": 10,
		"2K": 12,
		"4K": 20,
	},
	ModelNanobanana2: {
		"0.5K": 3,
		"1K":   6,
		"2K":   8,
		"4K":   12,
	},
	ModelSeedream45: {
		"2K": 6,
		"4K": 10,
	},
}

// VideoPricingConfig video generation pricing.
// Actual deduction is performed by provider.CalculateCredits.
var VideoPricingConfig = struct {
	BasePerSecond   map[string]int
	AudioMultiplier float64
}{
	BasePerSecond: map[string]int{
		"480p":  6,
		"720p":  10,
		"1080p": 16,
	},
	AudioMultiplier: 1.2,
}

// DefaultEcommerceModel ecommerce uses image model pricing
const DefaultEcommerceModel = ModelSeedream45

// GetImageCredits returns image generation credits
func GetImageCredits(model, size string) int {
	modelPricing, ok := configuredImagePricing()[model]
	if !ok {
		return 10
	}

	credits, ok := modelPricing[size]
	if !ok {
		maxCredits := 0
		for _, v := range modelPricing {
			if v > maxCredits {
				maxCredits = v
			}
		}
		if maxCredits > 0 {
			return maxCredits
		}
		return 10
	}
	return credits
}

func configuredImagePricing() map[string]map[string]int {
	pricing := make(map[string]map[string]int, len(ImagePricingConfig))
	for model, sizes := range ImagePricingConfig {
		pricing[model] = make(map[string]int, len(sizes))
		for size, credits := range sizes {
			pricing[model][size] = credits
		}
	}
	var overrides map[string]map[string]int
	if raw := config.GetRuntimeSettings().ImagePricingJSON; raw != "" && json.Unmarshal([]byte(raw), &overrides) == nil {
		for model, sizes := range overrides {
			pricing[model] = sizes
		}
	}
	for _, model := range config.GetModelCatalog() {
		if model.Enabled && model.Provider == "sub2api" && containsString(model.Modalities, "image") && len(model.ImagePrices) > 0 {
			pricing[model.ID] = model.ImagePrices
		}
	}
	return pricing
}

func containsString(values []string, value string) bool {
	for _, item := range values {
		if item == value { return true }
	}
	return false
}

func imagePricingItems(model string) []gin.H {
	sizes := configuredImagePricing()[model]
	keys := make([]string, 0, len(sizes))
	for size := range sizes {
		keys = append(keys, size)
	}
	sort.Strings(keys)
	items := make([]gin.H, 0, len(keys))
	for _, size := range keys {
		items = append(items, gin.H{"size": size, "credits": sizes[size]})
	}
	return items
}

// GetEcommerceCredits returns ecommerce credits
func GetEcommerceCredits(size string, count int) int {
	creditsPerImage := GetImageCredits(DefaultEcommerceModel, size)
	return creditsPerImage * count
}

// GetPricing returns complete pricing config
func GetPricing(c *gin.Context) {
	pricing := gin.H{
		"image": []gin.H{
			{"model": ModelNanobanana, "model_name": GetModelDisplayName(ModelNanobanana), "description": "基于 Gemini 3 Pro", "prices": imagePricingItems(ModelNanobanana)},
			{"model": ModelNanobanana2, "model_name": GetModelDisplayName(ModelNanobanana2), "description": "基于 Gemini 3.1 Flash", "prices": imagePricingItems(ModelNanobanana2)},
			{"model": ModelSeedream45, "model_name": GetModelDisplayName(ModelSeedream45), "description": "火山引擎图像模型", "prices": imagePricingItems(ModelSeedream45)},
		},
		"video": gin.H{
			"base_per_second":     VideoPricingConfig.BasePerSecond,
			"audio_multiplier":    VideoPricingConfig.AudioMultiplier,
			"veo_base_per_second": provider.VeoCreditsPerSecond,
		},
		"ecommerce": gin.H{
			"model":      DefaultEcommerceModel,
			"model_name": GetModelDisplayName(DefaultEcommerceModel),
			"prices":     configuredImagePricing()[DefaultEcommerceModel],
		},
		"exchange_rate": "1=10",
	}
	imageItems := pricing["image"].([]gin.H)
	for _, model := range config.GetModelCatalog() {
		if model.Enabled && model.Provider == "sub2api" && containsString(model.Modalities, "image") {
			imageItems = append(imageItems, gin.H{"model": model.ID, "model_name": model.Name, "description": "Sub2API 动态图片模型", "prices": imagePricingItems(model.ID)})
		}
	}
	pricing["image"] = imageItems

	c.JSON(http.StatusOK, pricing)
}
