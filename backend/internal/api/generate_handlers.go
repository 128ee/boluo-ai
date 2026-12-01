package api

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"google-ai-proxy/internal/db"
	"google-ai-proxy/internal/provider"
	"google-ai-proxy/internal/storage"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// updateGenerationFailed 更新生成记录为失败状态并退还钻石
func updateGenerationFailed(genID uint64, errMsg string, credits int, userID uint64) {
	err := db.DB.Transaction(func(tx *gorm.DB) error {
		var generation db.Generation
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).First(&generation, genID).Error; err != nil {
			return err
		}
		if generation.Status == "success" || generation.Status == "failed" || generation.Status == "expired" {
			return nil
		}
		result := tx.Model(&db.Generation{}).Where("id = ? AND status IN ?", genID, []string{"pending", "queued", "running", "generating"}).Updates(map[string]interface{}{
			"status": "failed", "error_msg": errMsg, "updated_at": time.Now(),
		})
		if result.Error != nil {
			return result.Error
		}
		if result.RowsAffected == 0 {
			return nil
		}
		if credits <= 0 || generation.UserID != userID {
			return nil
		}
		if err := tx.Model(&db.User{}).Where("id = ?", userID).Update("credits", gorm.Expr("credits + ?", credits)).Error; err != nil {
			return err
		}
		return recordCreditTransaction(tx, userID, credits, CreditTxTypeRefund, "generate", strconv.FormatUint(genID, 10), errMsg)
	})
	if err != nil {
		log.Printf("[Generation] 失败结算失败 [记录:%d]: %v", genID, err)
	}
}

// downloadImageAsBase64 从 URL 下载图片并转为 base64
func downloadImageAsBase64(imageURL string) (string, error) {
	parsed, err := url.Parse(strings.TrimSpace(imageURL))
	if err != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.Hostname() == "" || parsed.User != nil {
		return "", fmt.Errorf("无效的图片 URL")
	}
	transport := &http.Transport{DialContext: func(ctx context.Context, network, address string) (net.Conn, error) {
		host, port, err := net.SplitHostPort(address)
		if err != nil {
			return nil, err
		}
		ips, err := net.DefaultResolver.LookupIPAddr(ctx, host)
		if err != nil || len(ips) == 0 {
			return nil, fmt.Errorf("图片主机无法解析")
		}
		for _, resolved := range ips {
			if !isPublicImageIP(resolved.IP) {
				return nil, fmt.Errorf("图片 URL 不允许访问内网地址")
			}
		}
		return (&net.Dialer{Timeout: 10 * time.Second}).DialContext(ctx, network, net.JoinHostPort(ips[0].IP.String(), port))
	}}
	client := &http.Client{Timeout: 30 * time.Second, Transport: transport, CheckRedirect: func(_ *http.Request, _ []*http.Request) error {
		return http.ErrUseLastResponse
	}}
	resp, err := client.Get(parsed.String())
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("下载图片失败: status %d", resp.StatusCode)
	}
	if mediaType := strings.ToLower(strings.TrimSpace(strings.Split(resp.Header.Get("Content-Type"), ";")[0])); !strings.HasPrefix(mediaType, "image/") {
		return "", fmt.Errorf("URL 响应不是图片")
	}
	const maxImageBytes = 20 << 20
	if resp.ContentLength > maxImageBytes {
		return "", fmt.Errorf("图片超过 20 MB 限制")
	}

	data, err := io.ReadAll(io.LimitReader(resp.Body, maxImageBytes+1))
	if err != nil {
		return "", err
	}
	if len(data) == 0 || len(data) > maxImageBytes {
		return "", fmt.Errorf("图片大小无效或超过 20 MB 限制")
	}

	return base64.StdEncoding.EncodeToString(data), nil
}

func isPublicImageIP(ip net.IP) bool {
	if ip == nil || !ip.IsGlobalUnicast() || ip.IsPrivate() || ip.IsLoopback() || ip.IsLinkLocalUnicast() || ip.IsLinkLocalMulticast() || ip.IsMulticast() || ip.IsUnspecified() {
		return false
	}
	blocked := []string{"100.64.0.0/10", "192.0.0.0/24", "192.0.2.0/24", "198.18.0.0/15", "198.51.100.0/24", "203.0.113.0/24", "240.0.0.0/4", "2001:db8::/32"}
	for _, cidr := range blocked {
		_, subnet, _ := net.ParseCIDR(cidr)
		if subnet.Contains(ip) {
			return false
		}
	}
	return true
}

func createChargedGeneration(userID uint64, credits int, usage bool, req CreateGenerationRequest, note string) (*db.Generation, int, error) {
	var generation *db.Generation
	var balance int
	err := db.DB.Transaction(func(tx *gorm.DB) error {
		var user db.User
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Select("id", "credits", "status").First(&user, userID).Error; err != nil {
			return err
		}
		if user.Status != "active" || user.Credits < credits {
			return ErrInsufficientCredits
		}
		updates := map[string]interface{}{"credits": gorm.Expr("credits - ?", credits), "updated_at": time.Now()}
		if usage {
			updates["usage_count"] = gorm.Expr("usage_count + 1")
		}
		result := tx.Model(&db.User{}).Where("id = ? AND credits >= ? AND status = ?", userID, credits, "active").Updates(updates)
		if result.Error != nil {
			return result.Error
		}
		if result.RowsAffected == 0 {
			return ErrInsufficientCredits
		}
		balance = user.Credits - credits
		var err error
		generation, err = CreateGenerationWithTx(tx, userID, req)
		if err != nil {
			return err
		}
		return recordCreditTransaction(tx, userID, -credits, CreditTxTypeGenerateCost, "generate", strconv.FormatUint(generation.ID, 10), note)
	})
	if err != nil {
		return nil, 0, err
	}
	return generation, balance, nil
}

// UnifiedGenerate 统一生成接口（支持 image/video/ecommerce）
// POST /api/generate
func UnifiedGenerate(c *gin.Context) {
	userID := c.GetUint64("userID")
	if userID == 0 {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "请先登录"})
		return
	}

	var req UnifiedGenerateRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "请求格式无效: " + err.Error()})
		return
	}

	// 根据类型路由到不同处理
	switch req.Type {
	case "image":
		handleUnifiedImageGenerate(c, userID, req)
	case "video":
		handleUnifiedVideoGenerate(c, userID, req)
	case "ecommerce":
		handleUnifiedEcommerceGenerate(c, userID, req)
	default:
		c.JSON(http.StatusBadRequest, gin.H{"error": "不支持的生成类型: " + req.Type})
	}
}

// handleUnifiedImageGenerate 统一接口 - 图片生成
func handleUnifiedImageGenerate(c *gin.Context, userID uint64, req UnifiedGenerateRequest) {
	startTime := time.Now()
	userIDStr := strconv.FormatUint(userID, 10)

	user, ok := getActiveUser(c, userID)
	if !ok {
		return
	}

	// 验证图片数量
	if len(req.Images) > 3 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "最多上传 3 张图片"})
		return
	}

	// 从 params 中提取参数
	aspectRatio, _ := req.Params["aspectRatio"].(string)
	imageSize, _ := req.Params["imageSize"].(string)
	if aspectRatio == "" {
		aspectRatio = "1:1"
	}
	if imageSize == "" {
		imageSize = "2K"
	}

	// 获取模型，默认使用 Nanobanana
	model := req.Model
	if model == "" {
		model = ModelNanobanana
	}
	if _, err := provider.Get(model); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "图片模型不可用: " + err.Error()})
		return
	}

	mode := "text-to-image"
	if len(req.Images) > 0 {
		mode = "image-editing"
	}

	requiredCredits := GetImageCredits(model, imageSize)

	if user.Credits < requiredCredits {
		c.JSON(http.StatusPaymentRequired, gin.H{
			"error":            "钻石不足",
			"required_credits": requiredCredits,
			"current_balance":  user.Credits,
		})
		return
	}

	params := map[string]interface{}{
		"model":       model,
		"mode":        mode,
		"aspectRatio": aspectRatio,
		"imageSize":   imageSize,
	}
	if req.Mask != "" {
		params["mask"] = req.Mask
	}
	genReq := CreateGenerationRequest{
		Type:            "image",
		Prompt:          req.Prompt,
		ReferenceImages: req.Images,
		Params:          params,
		Images:          []string{},
		Status:          "generating",
		CreditsCost:     requiredCredits,
	}
	genRecord, remainingCredits, err := createChargedGeneration(userID, requiredCredits, true, genReq, "image generation")
	if err != nil {
		if errors.Is(err, ErrInsufficientCredits) {
			c.JSON(http.StatusPaymentRequired, gin.H{"error": "钻石不足或扣费失败"})
		} else {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "创建生成记录失败"})
		}
		return
	}
	genID := genRecord.ID

	// 后台生成
	go func() {
		defer func() {
			if recovered := recover(); recovered != nil {
				log.Printf("图像生成异常 [记录:%d]: %v", genID, recovered)
				updateGenerationFailed(genID, "生成任务发生内部错误", requiredCredits, userID)
			}
		}()
		inputBase64s := make([]string, 0, len(req.Images))
		for i, imgURL := range req.Images {
			base64Data, err := downloadImageAsBase64(imgURL)
			if err != nil {
				log.Printf("下载输入图像 %d 失败 [用户:%d]: %v", i+1, userID, err)
				updateGenerationFailed(genID, "获取输入图像失败", requiredCredits, userID)
				return
			}
			inputBase64s = append(inputBase64s, base64Data)
		}

		// 下载 mask 图片（局部重绘）
		var maskBase64 string
		if req.Mask != "" {
			maskBase64, err = downloadImageAsBase64(req.Mask)
			if err != nil {
				log.Printf("下载 mask 图片失败 [用户:%d]: %v", userID, err)
				updateGenerationFailed(genID, "获取 mask 图片失败", requiredCredits, userID)
				return
			}
		}

		// 统一使用归一化后的 model 变量，确保空值/非法值时也能正确路由
		generator, genErr := provider.Get(model)
		if genErr != nil {
			updateGenerationFailed(genID, "模型加载失败: "+genErr.Error(), requiredCredits, userID)
			return
		}

		result, genErr := generator.GenerateImage(req.Prompt, provider.ImageOptions{
			Model:       model,
			AspectRatio: aspectRatio,
			ImageSize:   imageSize,
			InputImages: inputBase64s,
			MaskImage:   maskBase64,
		})
		if genErr != nil {
			updateGenerationFailed(genID, "生成失败: "+genErr.Error(), requiredCredits, userID)
			return
		}

		outputImageURL, err := storage.UploadBase64Image(result.Data, userIDStr, "banana")
		if err != nil {
			log.Printf("图像结果上传失败 [用户:%d] [记录:%d]: %v", userID, genID, err)
			updateGenerationFailed(genID, "上传结果失败", requiredCredits, userID)
			return
		}

		imagesJSON, _ := json.Marshal([]string{outputImageURL})
		dbResult := db.DB.Model(&db.Generation{}).Where("id = ? AND status = ?", genID, "generating").Updates(map[string]interface{}{
			"images":     string(imagesJSON),
			"status":     "success",
			"updated_at": time.Now(),
		})
		if dbResult.Error != nil || dbResult.RowsAffected == 0 {
			log.Printf("图像生成完成状态未更新 [记录:%d] [错误:%v]", genID, dbResult.Error)
			return
		}

		log.Printf("图像生成成功 [用户:%d] [记录:%d]", userID, genID)
	}()

	log.Printf("图像生成任务创建 [用户:%d] [记录:%d]", userID, genID)

	resp := gin.H{
		"task_id":           genID,
		"status":            "generating",
		"credits_spent":     requiredCredits,
		"credits_remaining": remainingCredits,
	}

	logAPICall("/api/generate", req, http.StatusOK, resp, time.Since(startTime), userIDStr)
	c.JSON(http.StatusAccepted, resp)
}

// handleUnifiedVideoGenerate 统一接口 - 视频生成
func handleUnifiedVideoGenerate(c *gin.Context, userID uint64, req UnifiedGenerateRequest) {
	startTime := time.Now()

	user, ok := getActiveUser(c, userID)
	if !ok {
		return
	}

	// 从 params 提取视频参数
	mode, _ := req.Params["mode"].(string)
	resolution, _ := req.Params["resolution"].(string)
	ratio, _ := req.Params["ratio"].(string)
	duration := 5
	if d, ok := req.Params["duration"].(float64); ok {
		duration = int(d)
	}
	generateAudio := false
	if ga, ok := req.Params["generate_audio"].(bool); ok {
		generateAudio = ga
	}
	firstFrame, _ := req.Params["first_frame"].(string)
	lastFrame, _ := req.Params["last_frame"].(string)

	// 默认值
	if mode == "" {
		mode = "text-to-video"
	}
	if resolution == "" {
		resolution = "720p"
	}
	if ratio == "" {
		ratio = "16:9"
	}

	model := req.Model
	if model == "" {
		model = "doubao-seedance-1-5-pro-251215"
	}

	videoProvider := provider.GetVideoProviderForModel(model)
	if videoProvider == nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "不支持的视频模型: " + model})
		return
	}

	if !videoProvider.IsAvailable() {
		c.JSON(http.StatusServiceUnavailable, gin.H{"error": "视频生成服务暂不可用"})
		return
	}

	requiredCredits := videoProvider.CalculateCredits(resolution, duration, generateAudio)

	if user.Credits < requiredCredits {
		c.JSON(http.StatusPaymentRequired, gin.H{
			"error":            "钻石不足",
			"required_credits": requiredCredits,
			"current_balance":  user.Credits,
		})
		return
	}

	refImages := []string{}
	if firstFrame != "" {
		refImages = append(refImages, firstFrame)
	}
	if lastFrame != "" {
		refImages = append(refImages, lastFrame)
	}
	refImages = append(refImages, req.Images...)
	params := map[string]interface{}{
		"model": model, "provider": videoProvider.GetProviderName(), "mode": mode,
		"resolution": resolution, "ratio": ratio, "duration": duration, "generateAudio": generateAudio,
	}
	if firstFrame != "" {
		params["first_frame"] = firstFrame
	}
	if lastFrame != "" {
		params["last_frame"] = lastFrame
	}
	genReq := CreateGenerationRequest{Type: "video", Prompt: req.Prompt, ReferenceImages: refImages, Params: params, Status: "generating", CreditsCost: requiredCredits}
	genRecord, remainingCredits, err := createChargedGeneration(userID, requiredCredits, false, genReq, "video generation")
	if err != nil {
		if errors.Is(err, ErrInsufficientCredits) {
			c.JSON(http.StatusPaymentRequired, gin.H{"error": "钻石不足或扣费失败"})
		} else {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "创建视频任务失败"})
		}
		return
	}
	genID := genRecord.ID

	// 下载首帧/尾帧
	var firstFrameBase64, lastFrameBase64 string
	if firstFrame != "" {
		firstFrameBase64, err = downloadImageAsBase64(firstFrame)
		if err != nil {
			updateGenerationFailed(genID, "获取首帧图片失败", requiredCredits, userID)
			c.JSON(http.StatusInternalServerError, gin.H{"error": "获取首帧图片失败"})
			return
		}
	}
	if lastFrame != "" {
		lastFrameBase64, err = downloadImageAsBase64(lastFrame)
		if err != nil {
			updateGenerationFailed(genID, "获取尾帧图片失败", requiredCredits, userID)
			c.JSON(http.StatusInternalServerError, gin.H{"error": "获取尾帧图片失败"})
			return
		}
	}

	// 下载参考图（Veo 3.1 支持最多 3 张）
	var refImageBase64s []string
	if len(req.Images) > 0 {
		for i, imgURL := range req.Images {
			if i >= 3 {
				break
			}
			base64Data, err := downloadImageAsBase64(imgURL)
			if err != nil {
				log.Printf("[Video] 下载参考图 %d 失败: %v", i+1, err)
				continue
			}
			refImageBase64s = append(refImageBase64s, base64Data)
		}
	}

	result, err := videoProvider.CreateVideoTask(provider.VideoGenerateRequest{
		Model:           model,
		Prompt:          req.Prompt,
		Mode:            mode,
		Resolution:      resolution,
		Ratio:           ratio,
		Duration:        duration,
		GenerateAudio:   generateAudio,
		FirstFrame:      firstFrameBase64,
		LastFrame:       lastFrameBase64,
		ReferenceImages: refImageBase64s,
	})

	if err != nil {
		updateGenerationFailed(genID, "视频服务创建任务失败", requiredCredits, userID)
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	updateResult := db.DB.Model(&db.Generation{}).Where("id = ? AND status = ?", genID, "generating").Updates(map[string]interface{}{"task_id": result.TaskID, "status": "queued", "updated_at": time.Now()})
	if updateResult.Error != nil || updateResult.RowsAffected == 0 {
		updateGenerationFailed(genID, "保存视频服务商任务失败，已自动退还钻石", requiredCredits, userID)
		c.JSON(http.StatusConflict, gin.H{"error": "任务已被终止或无法保存服务商任务编号"})
		return
	}
	log.Printf("[Video] 任务创建成功 [用户:%d] [内部ID:%d] [服务商ID:%s]", userID, genID, result.TaskID)

	resp := gin.H{
		"task_id":           genID,
		"provider_task_id":  result.TaskID,
		"status":            "queued",
		"credits_spent":     requiredCredits,
		"credits_remaining": remainingCredits,
	}

	userIDStr := strconv.FormatUint(userID, 10)
	logAPICall("/api/generate", req, http.StatusOK, resp, time.Since(startTime), userIDStr)
	c.JSON(http.StatusOK, resp)
}

// handleUnifiedEcommerceGenerate 统一接口 - 商品组图
func handleUnifiedEcommerceGenerate(c *gin.Context, userID uint64, req UnifiedGenerateRequest) {
	startTime := time.Now()
	userIDStr := strconv.FormatUint(userID, 10)

	user, ok := getActiveUser(c, userID)
	if !ok {
		return
	}

	// 验证图片
	if len(req.Images) < 1 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "请至少上传1张参考图片"})
		return
	}
	if len(req.Images) > 3 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "最多上传3张参考图片"})
		return
	}

	// 从 params 提取参数
	outputCount := 7
	if oc, ok := req.Params["outputCount"].(float64); ok {
		outputCount = int(oc)
	}
	if outputCount < 5 || outputCount > 15 {
		outputCount = 7
	}
	aspectRatio, _ := req.Params["aspectRatio"].(string)
	imageSize, _ := req.Params["imageSize"].(string)
	imageType, _ := req.Params["imageType"].(string)
	ecommerceType, _ := req.Params["ecommerceType"].(string)

	if aspectRatio == "" {
		aspectRatio = "1:1"
	}
	if imageSize == "" {
		imageSize = "2K"
	}

	promptSuffix := GenerateEcommercePromptSuffix(imageType, ecommerceType, outputCount)
	fullPrompt := req.Prompt + promptSuffix

	requiredCredits := GetEcommerceCredits(imageSize, outputCount)

	if user.Credits < requiredCredits {
		c.JSON(http.StatusPaymentRequired, gin.H{
			"error":            "钻石不足",
			"required_credits": requiredCredits,
			"current_balance":  user.Credits,
		})
		return
	}

	modelID := req.Model
	if modelID == "" {
		modelID = DefaultEcommerceModel
	}

	// 上传输入图片
	inputURLs := make([]string, 0, len(req.Images))
	for i, img := range req.Images {
		url, err := storage.UploadBase64Image(img, userIDStr, "ecommerce-input")
		if err != nil {
			log.Printf("[电商中心] 上传输入图片 %d 失败: %v", i+1, err)
			c.JSON(http.StatusInternalServerError, gin.H{"error": "上传图片失败"})
			return
		}
		inputURLs = append(inputURLs, url)
	}

	// 创建生成记录
	params := map[string]interface{}{
		"model":         modelID,
		"mode":          "multi-image-group",
		"aspectRatio":   aspectRatio,
		"imageSize":     imageSize,
		"outputCount":   outputCount,
		"imageType":     imageType,
		"ecommerceType": ecommerceType,
	}
	genReq := CreateGenerationRequest{
		Type:            "image",
		Prompt:          fullPrompt,
		ReferenceImages: inputURLs,
		Params:          params,
		Images:          []string{},
		Status:          "generating",
		CreditsCost:     requiredCredits,
	}
	genRecord, remainingCredits, err := createChargedGeneration(userID, requiredCredits, true, genReq, "ecommerce generation")
	if err != nil {
		if errors.Is(err, ErrInsufficientCredits) {
			c.JSON(http.StatusPaymentRequired, gin.H{"error": "钻石不足或扣费失败"})
		} else {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "创建生成记录失败"})
		}
		return
	}
	genID := genRecord.ID

	// 后台生成
	go func() {
		defer func() {
			if recovered := recover(); recovered != nil {
				log.Printf("电商组图生成异常 [记录:%d]: %v", genID, recovered)
				updateGenerationFailed(genID, "生成任务发生内部错误", requiredCredits, userID)
			}
		}()
		generator, err := provider.Get(modelID)
		if err != nil {
			updateGenerationFailed(genID, "模型加载失败", requiredCredits, userID)
			return
		}

		multiGen, ok := generator.(provider.MultiImageGenerator)
		if !ok || !multiGen.SupportsMultiImage() {
			updateGenerationFailed(genID, "所选模型不支持多图生组图", requiredCredits, userID)
			return
		}

		result, genErr := multiGen.GenerateMultiImage(fullPrompt, req.Images, outputCount, provider.ImageOptions{
			AspectRatio: aspectRatio,
			ImageSize:   imageSize,
		})
		if genErr != nil {
			updateGenerationFailed(genID, "生成失败: "+genErr.Error(), requiredCredits, userID)
			return
		}

		outputURLs := make([]string, 0, len(result.Images))
		for i, img := range result.Images {
			url, err := storage.UploadBase64Image(img.Data, userIDStr, "ecommerce-output")
			if err != nil {
				log.Printf("[电商中心] 上传输出图片 %d 失败: %v", i+1, err)
				continue
			}
			outputURLs = append(outputURLs, url)
		}

		if len(outputURLs) == 0 {
			updateGenerationFailed(genID, "所有图片上传失败", requiredCredits, userID)
			return
		}

		actualCreditsSpent := GetEcommerceCredits(imageSize, len(outputURLs))
		outputImagesJSON, _ := json.Marshal(outputURLs)
		settleErr := db.DB.Transaction(func(tx *gorm.DB) error {
			var generation db.Generation
			if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).First(&generation, genID).Error; err != nil {
				return err
			}
			if generation.Status != "generating" {
				return nil
			}
			if err := tx.Model(&db.Generation{}).Where("id = ? AND status = ?", genID, "generating").Updates(map[string]interface{}{
				"images": string(outputImagesJSON), "credits_cost": actualCreditsSpent, "status": "success", "updated_at": time.Now(),
			}).Error; err != nil {
				return err
			}
			refundAmount := generation.CreditsCost - actualCreditsSpent
			if refundAmount <= 0 {
				return nil
			}
			if err := tx.Model(&db.User{}).Where("id = ?", generation.UserID).Update("credits", gorm.Expr("credits + ?", refundAmount)).Error; err != nil {
				return err
			}
			return recordCreditTransaction(tx, generation.UserID, refundAmount, CreditTxTypeRefund, "generate", strconv.FormatUint(genID, 10), "ecommerce partial refund")
		})
		if settleErr != nil {
			log.Printf("[电商中心] 完成结算失败 [记录:%d] [错误:%v]", genID, settleErr)
			return
		}

		log.Printf("[电商中心] 生成成功 [用户:%d] [记录:%d]: 输出%d张", userID, genID, len(outputURLs))
	}()

	log.Printf("[电商中心] 生成任务创建 [用户:%d] [记录:%d]", userID, genID)

	resp := gin.H{
		"task_id":           genID,
		"status":            "generating",
		"credits_spent":     requiredCredits,
		"credits_remaining": remainingCredits,
	}

	logAPICall("/api/generate", req, http.StatusAccepted, resp, time.Since(startTime), userIDStr)
	c.JSON(http.StatusAccepted, resp)
}
