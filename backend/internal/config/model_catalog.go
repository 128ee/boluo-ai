package config

import (
	"encoding/json"
	"errors"
	"strings"
)

type ModelConfig struct {
	ID                 string         `json:"id"`
	Name               string         `json:"name"`
	Provider           string         `json:"provider"`
	Modalities         []string       `json:"modalities"`
	Enabled            bool           `json:"enabled"`
	CustomerModalities []string       `json:"customer_modalities,omitempty"`
	ImagePrices        map[string]int `json:"image_prices,omitempty"`
	VideoCreditsPerSec int            `json:"video_credits_per_second,omitempty"`
	ChatInputPer1K     int            `json:"chat_input_credits_per_1k,omitempty"`
	ChatOutputPer1K    int            `json:"chat_output_credits_per_1k,omitempty"`
}

func (model ModelConfig) IsEnabledFor(modality string) bool {
	if len(model.CustomerModalities) > 0 {
		for _, allowed := range model.CustomerModalities {
			if allowed == modality {
				return true
			}
		}
		return false
	}
	return model.Enabled && containsModality(model.Modalities, modality)
}

func containsModality(values []string, value string) bool {
	for _, item := range values {
		if item == value {
			return true
		}
	}
	return false
}

func GetModelCatalog() []ModelConfig {
	raw := strings.TrimSpace(GetRuntimeSettings().ModelCatalogJSON)
	if raw == "" {
		return nil
	}
	var models []ModelConfig
	if json.Unmarshal([]byte(raw), &models) != nil {
		return nil
	}
	return models
}

func ValidateModelCatalog(raw string) error {
	if strings.TrimSpace(raw) == "" {
		return nil
	}
	var models []ModelConfig
	if err := json.Unmarshal([]byte(raw), &models); err != nil || len(models) > 500 {
		return errors.New("模型清单格式无效")
	}
	seen := make(map[string]bool, len(models))
	for _, model := range models {
		id := strings.TrimSpace(model.ID)
		if id == "" || len(id) > 200 || seen[id] || strings.TrimSpace(model.Name) == "" || len(model.Name) > 200 {
			return errors.New("模型 ID 和名称必须有效且 ID 不能重复")
		}
		seen[id] = true
		if model.Provider != "sub2api" {
			return errors.New("当前模型清单仅支持 Sub2API 模型")
		}
		if len(model.Modalities) == 0 {
			return errors.New("每个模型至少选择一种用途")
		}
		modalities := make(map[string]bool, len(model.Modalities))
		for _, modality := range model.Modalities {
			if modality != "chat" && modality != "image" && modality != "video" {
				return errors.New("模型用途仅支持 chat、image、video")
			}
			if modalities[modality] {
				return errors.New("模型用途不能重复")
			}
			modalities[modality] = true
		}
		customerModalities := make(map[string]bool, len(model.CustomerModalities))
		for _, modality := range model.CustomerModalities {
			if !modalities[modality] || customerModalities[modality] {
				return errors.New("客户可用用途必须来自模型已选择用途且不能重复")
			}
			customerModalities[modality] = true
		}
		if model.IsEnabledFor("image") {
			if len(model.ImagePrices) == 0 {
				return errors.New("图片模型至少需要设置一个尺寸价格")
			}
			for size, credits := range model.ImagePrices {
				if strings.TrimSpace(size) == "" || credits <= 0 || credits > 100000000 {
					return errors.New("图片模型的尺寸价格必须为正数")
				}
			}
		}
		if model.IsEnabledFor("video") && (model.VideoCreditsPerSec <= 0 || model.VideoCreditsPerSec > 10000000) {
			return errors.New("视频模型每秒价格必须为正数")
		}
		if model.ChatInputPer1K < 0 || model.ChatOutputPer1K < 0 || model.ChatInputPer1K > 100000000 || model.ChatOutputPer1K > 100000000 {
			return errors.New("对话模型价格不能为负数或超过上限")
		}
	}
	return nil
}
