package api

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"google-ai-proxy/internal/db"
	"google-ai-proxy/internal/provider"
	"google-ai-proxy/internal/storage"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

var (
	ErrGenerationNotFound     = errors.New("generation not found")
	ErrGenerationNotRetryable = errors.New("generation is not retryable")
	ErrRetryInProgress        = errors.New("generation retry is already in progress")
	ErrInsufficientCredits    = errors.New("insufficient credits")
	ErrRetryProvider          = errors.New("retry provider unavailable")
	ErrRetryExecutionFailed   = errors.New("retry execution failed")
)

const maxGenerationRetries = 3

// RetryGenerationResult contains the newly created retry task and its charge.
type RetryGenerationResult struct {
	Generation *db.Generation
	Credits    int
}

// RetryGeneration creates a new task from a failed or expired generation.
// The original row remains immutable and the new charge is recorded atomically.
func RetryGeneration(generationID uint64) (*RetryGenerationResult, error) {
	var source db.Generation
	var retry db.Generation
	var credits int

	err := db.DB.Transaction(func(tx *gorm.DB) error {
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).First(&source, generationID).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return ErrGenerationNotFound
			}
			return err
		}
		if source.Status != "failed" && source.Status != "expired" {
			return ErrGenerationNotRetryable
		}
		if source.RetryCount >= maxGenerationRetries {
			return fmt.Errorf("%w: retry limit reached", ErrGenerationNotRetryable)
		}
		var activeRetry db.Generation
		if err := tx.Where("retry_of_id = ? AND status IN ?", source.ID, []string{"pending", "queued", "running", "generating"}).First(&activeRetry).Error; err == nil {
			return ErrRetryInProgress
		} else if !errors.Is(err, gorm.ErrRecordNotFound) {
			return err
		}

		params := decodeGenerationParams(source.Params)
		if source.Type == "image" {
			if _, err := provider.Get(stringParam(params, "model", ModelNanobanana)); err != nil {
				return fmt.Errorf("%w: %v", ErrRetryProvider, err)
			}
		} else if source.Type == "video" {
			videoProvider := provider.GetVideoProviderForModel(stringParam(params, "model", ""))
			if videoProvider == nil || !videoProvider.IsAvailable() {
				return ErrRetryProvider
			}
		} else {
			return fmt.Errorf("%w: unsupported generation type %s", ErrGenerationNotRetryable, source.Type)
		}

		credits = source.CreditsCost
		if credits <= 0 {
			computedCredits, priceErr := retryCredits(source, params)
			if priceErr != nil {
				return priceErr
			}
			credits = computedCredits
		}
		if credits <= 0 {
			return fmt.Errorf("%w: original task has no charge", ErrGenerationNotRetryable)
		}
		var user db.User
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).First(&user, source.UserID).Error; err != nil {
			return err
		}
		if user.Status != "active" {
			return fmt.Errorf("%w: user account is not active", ErrGenerationNotRetryable)
		}
		if user.Credits < credits {
			return ErrInsufficientCredits
		}
		retriedAt := time.Now()
		if err := tx.Model(&db.Generation{}).Where("id = ?", source.ID).Updates(map[string]interface{}{
			"retry_count":   source.RetryCount + 1,
			"last_retry_at": retriedAt,
		}).Error; err != nil {
			return err
		}
		balance := user.Credits - credits
		updates := map[string]interface{}{"credits": balance, "updated_at": time.Now()}
		if source.Type == "image" {
			updates["usage_count"] = gorm.Expr("usage_count + 1")
		}
		if err := tx.Model(&db.User{}).Where("id = ?", user.ID).Updates(updates).Error; err != nil {
			return err
		}

		retryParams := cloneParams(params)
		retryParams["retry_of_id"] = source.ID
		refs := decodeStringSlice(source.ReferenceImages)
		status := "generating"
		if source.Type == "video" {
			status = "pending"
		}
		retry = db.Generation{
			UserID:          source.UserID,
			RetryOfID:       &source.ID,
			Type:            source.Type,
			Prompt:          source.Prompt,
			ReferenceImages: encodeStringSlice(refs),
			Params:          encodeParams(retryParams),
			Images:          "[]",
			Status:          status,
			CreditsCost:     credits,
			CreatedAt:       time.Now(),
			UpdatedAt:       time.Now(),
		}
		if err := tx.Create(&retry).Error; err != nil {
			return err
		}
		if err := recordCreditTransaction(tx, user.ID, -credits, CreditTxTypeGenerateCost, "generate_retry", strconv.FormatUint(retry.ID, 10), "管理员重试生成任务"); err != nil {
			return err
		}
		return nil
	})
	if err != nil {
		return nil, err
	}

	if retry.Type == "video" {
		if err := startRetryVideoGeneration(&retry); err != nil {
			updateGenerationFailed(retry.ID, "重试创建视频任务失败: "+err.Error(), credits, retry.UserID)
			retry.Status = "failed"
			return &RetryGenerationResult{Generation: &retry, Credits: credits}, fmt.Errorf("%w: %v", ErrRetryExecutionFailed, err)
		}
	} else {
		go startRetryImageGeneration(&retry)
	}
	return &RetryGenerationResult{Generation: &retry, Credits: credits}, nil
}

func retryCredits(source db.Generation, params map[string]interface{}) (int, error) {
	model := stringParam(params, "model", ModelNanobanana)
	size := stringParam(params, "imageSize", "2K")
	if source.Type == "video" {
		videoProvider := provider.GetVideoProviderForModel(model)
		if videoProvider == nil {
			return 0, ErrRetryProvider
		}
		return videoProvider.CalculateCredits(stringParam(params, "resolution", "720p"), intParam(params, "duration", 5), boolParam(params, "generateAudio", false)), nil
	}
	if stringParam(params, "mode", "") == "multi-image-group" {
		return GetEcommerceCredits(size, intParam(params, "outputCount", 7)), nil
	}
	return GetImageCredits(model, size), nil
}

func startRetryImageGeneration(gen *db.Generation) {
	defer func() {
		if recovered := recover(); recovered != nil {
			updateGenerationFailed(gen.ID, fmt.Sprintf("重试生成异常: %v", recovered), gen.CreditsCost, gen.UserID)
		}
	}()

	params := decodeGenerationParams(gen.Params)
	model := stringParam(params, "model", ModelNanobanana)
	aspectRatio := stringParam(params, "aspectRatio", "1:1")
	imageSize := stringParam(params, "imageSize", "2K")
	refs := decodeStringSlice(gen.ReferenceImages)
	inputImages := make([]string, 0, len(refs))
	for i, ref := range refs {
		data, err := decodeImageInput(ref)
		if err != nil {
			updateGenerationFailed(gen.ID, fmt.Sprintf("获取第 %d 张输入图像失败", i+1), gen.CreditsCost, gen.UserID)
			return
		}
		inputImages = append(inputImages, data)
	}

	if stringParam(params, "mode", "") == "multi-image-group" {
		generator, err := provider.Get(model)
		if err != nil {
			updateGenerationFailed(gen.ID, "模型加载失败: "+err.Error(), gen.CreditsCost, gen.UserID)
			return
		}
		multiGen, ok := generator.(provider.MultiImageGenerator)
		if !ok || !multiGen.SupportsMultiImage() {
			updateGenerationFailed(gen.ID, "所选模型不支持多图生组图", gen.CreditsCost, gen.UserID)
			return
		}
		outputCount := intParam(params, "outputCount", 7)
		result, err := multiGen.GenerateMultiImage(gen.Prompt, inputImages, outputCount, provider.ImageOptions{Model: model, AspectRatio: aspectRatio, ImageSize: imageSize})
		if err != nil {
			updateGenerationFailed(gen.ID, "生成失败: "+err.Error(), gen.CreditsCost, gen.UserID)
			return
		}
		outputURLs := make([]string, 0, len(result.Images))
		for _, image := range result.Images {
			url, uploadErr := storage.UploadBase64Image(image.Data, strconv.FormatUint(gen.UserID, 10), "ecommerce-output")
			if uploadErr == nil {
				outputURLs = append(outputURLs, url)
			}
		}
		if len(outputURLs) == 0 {
			updateGenerationFailed(gen.ID, "所有图片上传失败", gen.CreditsCost, gen.UserID)
			return
		}
		imagesJSON, _ := json.Marshal(outputURLs)
		db.DB.Model(&db.Generation{}).Where("id = ? AND status = ?", gen.ID, "generating").Updates(map[string]interface{}{"images": string(imagesJSON), "status": "success", "updated_at": time.Now()})
		return
	}

	mask := ""
	if rawMask := stringParam(params, "mask", ""); rawMask != "" {
		var err error
		mask, err = decodeImageInput(rawMask)
		if err != nil {
			updateGenerationFailed(gen.ID, "获取蒙版图片失败", gen.CreditsCost, gen.UserID)
			return
		}
	}
	generator, err := provider.Get(model)
	if err != nil {
		updateGenerationFailed(gen.ID, "模型加载失败: "+err.Error(), gen.CreditsCost, gen.UserID)
		return
	}
	result, err := generator.GenerateImage(gen.Prompt, provider.ImageOptions{Model: model, AspectRatio: aspectRatio, ImageSize: imageSize, InputImages: inputImages, MaskImage: mask})
	if err != nil {
		updateGenerationFailed(gen.ID, "生成失败: "+err.Error(), gen.CreditsCost, gen.UserID)
		return
	}
	url, err := storage.UploadBase64Image(result.Data, strconv.FormatUint(gen.UserID, 10), "banana")
	if err != nil {
		updateGenerationFailed(gen.ID, "上传结果失败", gen.CreditsCost, gen.UserID)
		return
	}
	imagesJSON, _ := json.Marshal([]string{url})
	db.DB.Model(&db.Generation{}).Where("id = ? AND status = ?", gen.ID, "generating").Updates(map[string]interface{}{"images": string(imagesJSON), "status": "success", "updated_at": time.Now()})
}

func startRetryVideoGeneration(gen *db.Generation) (resultErr error) {
	defer func() {
		if recovered := recover(); recovered != nil {
			resultErr = fmt.Errorf("重试创建视频任务异常: %v", recovered)
		}
	}()

	params := decodeGenerationParams(gen.Params)
	model := stringParam(params, "model", "")
	videoProvider := provider.GetVideoProviderForModel(model)
	if videoProvider == nil || !videoProvider.IsAvailable() {
		return ErrRetryProvider
	}
	refs := decodeStringSlice(gen.ReferenceImages)
	mode := stringParam(params, "mode", "text-to-video")
	firstFrame, lastFrame := "", ""
	startIndex := 0
	if raw := stringParam(params, "first_frame", ""); raw != "" {
		decoded, err := decodeImageInput(raw)
		if err != nil {
			return fmt.Errorf("获取首帧图片失败: %w", err)
		}
		firstFrame = decoded
		startIndex++
	}
	if raw := stringParam(params, "last_frame", ""); raw != "" {
		decoded, err := decodeImageInput(raw)
		if err != nil {
			return fmt.Errorf("获取尾帧图片失败: %w", err)
		}
		lastFrame = decoded
		startIndex++
	}
	if firstFrame == "" && mode != "text-to-video" && len(refs) > 0 {
		decoded, err := decodeImageInput(refs[0])
		if err != nil {
			return fmt.Errorf("获取首帧图片失败: %w", err)
		}
		firstFrame = decoded
		startIndex = 1
	}
	if lastFrame == "" && mode != "text-to-video" && len(refs) > startIndex {
		decoded, err := decodeImageInput(refs[startIndex])
		if err != nil {
			return fmt.Errorf("获取尾帧图片失败: %w", err)
		}
		lastFrame = decoded
		startIndex++
	}
	referenceImages := make([]string, 0, len(refs)-startIndex)
	for _, ref := range refs[startIndex:] {
		data, err := decodeImageInput(ref)
		if err != nil {
			return fmt.Errorf("获取视频参考图失败: %w", err)
		}
		referenceImages = append(referenceImages, data)
	}
	generateAudio := boolParam(params, "generateAudio", boolParam(params, "generate_audio", false))
	result, err := videoProvider.CreateVideoTask(provider.VideoGenerateRequest{
		Model: model, Prompt: gen.Prompt, Mode: mode,
		Resolution: stringParam(params, "resolution", "720p"), Ratio: stringParam(params, "ratio", "16:9"),
		Duration: intParam(params, "duration", 5), GenerateAudio: generateAudio,
		FirstFrame: firstFrame, LastFrame: lastFrame, ReferenceImages: referenceImages,
	})
	if err != nil {
		return err
	}
	if result == nil || strings.TrimSpace(result.TaskID) == "" {
		return fmt.Errorf("服务商未返回任务号")
	}
	return db.DB.Model(&db.Generation{}).Where("id = ? AND status = ?", gen.ID, "pending").Updates(map[string]interface{}{"task_id": result.TaskID, "status": "queued", "updated_at": time.Now()}).Error
}

func decodeGenerationParams(raw string) map[string]interface{} {
	params := make(map[string]interface{})
	if raw != "" {
		_ = json.Unmarshal([]byte(raw), &params)
	}
	return params
}

func cloneParams(params map[string]interface{}) map[string]interface{} {
	result := make(map[string]interface{}, len(params))
	for key, value := range params {
		result[key] = value
	}
	return result
}

func decodeStringSlice(raw string) []string {
	var values []string
	if raw != "" {
		_ = json.Unmarshal([]byte(raw), &values)
	}
	return values
}

func encodeStringSlice(values []string) string {
	b, _ := json.Marshal(values)
	return string(b)
}

func encodeParams(values map[string]interface{}) string {
	b, _ := json.Marshal(values)
	return string(b)
}

func stringParam(params map[string]interface{}, key, fallback string) string {
	if value, ok := params[key].(string); ok && strings.TrimSpace(value) != "" {
		return value
	}
	return fallback
}

func intParam(params map[string]interface{}, key string, fallback int) int {
	switch value := params[key].(type) {
	case float64:
		return int(value)
	case int:
		return value
	case json.Number:
		if parsed, err := value.Int64(); err == nil {
			return int(parsed)
		}
	}
	return fallback
}

func boolParam(params map[string]interface{}, key string, fallback bool) bool {
	if value, ok := params[key].(bool); ok {
		return value
	}
	return fallback
}

func decodeImageInput(value string) (string, error) {
	value = strings.TrimSpace(value)
	if value == "" {
		return "", fmt.Errorf("图片为空")
	}
	if strings.HasPrefix(value, "data:") {
		parts := strings.SplitN(value, ",", 2)
		if len(parts) != 2 {
			return "", fmt.Errorf("图片 data URL 无效")
		}
		if _, err := base64.StdEncoding.DecodeString(parts[1]); err != nil {
			return "", err
		}
		return parts[1], nil
	}
	if strings.HasPrefix(value, "http://") || strings.HasPrefix(value, "https://") {
		return downloadImageAsBase64(value)
	}
	if _, err := base64.StdEncoding.DecodeString(value); err == nil {
		return value, nil
	}
	return "", fmt.Errorf("无法识别的图片格式")
}
