package provider

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"google-ai-proxy/internal/config"
)

const (
	sub2APIImageID = "sub2api-image"
	sub2APIVideoID = "sub2api-video"
)

type Sub2APIImageProvider struct {
	model string
}

// FetchSub2APIModels reads the OpenAI-compatible model list exposed by Sub2API.
func FetchSub2APIModels() ([]config.ModelConfig, error) {
	body, err := sub2APICall("GET", "/v1/models", nil)
	if err != nil {
		return nil, err
	}
	var response struct {
		Data []struct {
			ID      string `json:"id"`
			Name    string `json:"name"`
			OwnedBy string `json:"owned_by"`
		} `json:"data"`
	}
	if err := json.Unmarshal(body, &response); err != nil {
		return nil, fmt.Errorf("解析 Sub2API 模型列表失败: %w", err)
	}
	models := make([]config.ModelConfig, 0, len(response.Data))
	for _, item := range response.Data {
		id := strings.TrimSpace(item.ID)
		if id == "" {
			continue
		}
		name := strings.TrimSpace(item.Name)
		if name == "" {
			name = id
		}
		models = append(models, config.ModelConfig{ID: id, Name: name, Provider: "sub2api", Enabled: false, Modalities: []string{"chat"}})
	}
	return models, nil
}

func init() {
	Register(sub2APIImageID, &Sub2APIImageProvider{})
	RegisterModel(sub2APIVideoID, "sub2api")
	RegisterVideoProvider("sub2api", &Sub2APIVideoProvider{})
}

func (s *Sub2APIImageProvider) ID() string {
	if s.model != "" {
		return s.model
	}
	return sub2APIImageID
}
func (s *Sub2APIImageProvider) Name() string {
	if s.model != "" {
		return s.model
	}
	return "Sub2API 图片"
}
func (s *Sub2APIImageProvider) Provider() string { return "sub2api" }
func (s *Sub2APIImageProvider) IsAvailable() bool {
	return config.IsSub2APIEnabled() && config.GetSub2APIBaseURL() != "" && config.GetSub2APIKey() != "" && (s.model != "" || config.GetSub2APIImageModel() != "")
}

func (s *Sub2APIImageProvider) GenerateImage(prompt string, opts ImageOptions) (*ImageResult, error) {
	if !s.IsAvailable() {
		return nil, fmt.Errorf("Sub2API 服务未配置或未启用")
	}
	payload := map[string]interface{}{
		"model":           config.GetSub2APIImageModel(),
		"prompt":          prompt,
		"n":               1,
		"response_format": "b64_json",
	}
	if s.model != "" {
		payload["model"] = s.model
	}
	if payload["model"] == "" {
		return nil, fmt.Errorf("未配置 Sub2API 图片模型")
	}
	if opts.ImageSize != "" {
		payload["size"] = opts.ImageSize
	}
	if len(opts.InputImages) > 0 {
		payload["image"] = opts.InputImages
	}
	var response struct {
		Data []struct {
			B64JSON string `json:"b64_json"`
			URL     string `json:"url"`
		} `json:"data"`
		Error interface{} `json:"error"`
	}
	body, err := sub2APICall("POST", config.GetSub2APIImageEndpoint(), payload)
	if err != nil {
		return nil, err
	}
	if err := json.Unmarshal(body, &response); err != nil {
		return nil, fmt.Errorf("解析 Sub2API 图片响应失败: %w", err)
	}
	if len(response.Data) == 0 {
		return nil, fmt.Errorf("Sub2API 未返回图片")
	}
	item := response.Data[0]
	if item.B64JSON != "" {
		return &ImageResult{Data: item.B64JSON, MimeType: "image/png"}, nil
	}
	if item.URL == "" {
		return nil, fmt.Errorf("Sub2API 图片响应缺少 url 或 b64_json")
	}
	data, mimeType, err := downloadImageData(item.URL)
	if err != nil {
		return nil, err
	}
	return &ImageResult{Data: data, MimeType: mimeType}, nil
}

type Sub2APIVideoProvider struct {
	model string
}

func (s *Sub2APIVideoProvider) GetProviderName() string { return "sub2api" }
func (s *Sub2APIVideoProvider) IsAvailable() bool {
	return config.IsSub2APIEnabled() && config.GetSub2APIBaseURL() != "" && config.GetSub2APIKey() != "" && (s.model != "" || config.GetSub2APIVideoModel() != "")
}
func (s *Sub2APIVideoProvider) GetSupportedModels() []VideoModel {
	model := config.GetSub2APIVideoModel()
	if s.model != "" {
		model = s.model
	}
	return []VideoModel{{ID: s.modelOrID(), Name: "Sub2API · " + model, Provider: "sub2api", Description: "Sub2API 中转视频模型"}}
}
func (s *Sub2APIVideoProvider) CalculateCredits(resolution string, duration int, generateAudio bool) int {
	if duration < 1 {
		duration = 5
	}
	credits := 10
	if s.model != "" {
		for _, item := range config.GetModelCatalog() {
			if item.ID == s.model && item.VideoCreditsPerSec > 0 {
				credits = item.VideoCreditsPerSec
				break
			}
		}
	}
	return duration * credits
}

func (s *Sub2APIVideoProvider) CreateVideoTask(req VideoGenerateRequest) (*VideoTaskResult, error) {
	if !s.IsAvailable() {
		return nil, fmt.Errorf("Sub2API 服务未配置或未启用")
	}
	payload := map[string]interface{}{
		"model": s.videoModel(), "prompt": req.Prompt,
		"duration": req.Duration, "resolution": req.Resolution, "aspect_ratio": req.Ratio,
		"generate_audio": req.GenerateAudio,
	}
	if payload["model"] == "" {
		return nil, fmt.Errorf("未配置 Sub2API 视频模型")
	}
	if req.FirstFrame != "" {
		payload["first_frame"] = "data:image/png;base64," + req.FirstFrame
	}
	if req.LastFrame != "" {
		payload["last_frame"] = "data:image/png;base64," + req.LastFrame
	}
	body, err := sub2APICall("POST", config.GetSub2APIVideoEndpoint(), payload)
	if err != nil {
		return nil, err
	}
	var response map[string]interface{}
	if err := json.Unmarshal(body, &response); err != nil {
		return nil, fmt.Errorf("解析 Sub2API 视频响应失败: %w", err)
	}
	id := firstString(response, "id", "task_id")
	if id == "" {
		if data, ok := response["data"].(map[string]interface{}); ok {
			id = firstString(data, "id", "task_id")
		}
	}
	if id == "" {
		return nil, fmt.Errorf("Sub2API 视频响应缺少任务 ID")
	}
	return &VideoTaskResult{TaskID: id, Status: "queued"}, nil
}

func (s *Sub2APIVideoProvider) videoModel() string {
	if s.model != "" {
		return s.model
	}
	return config.GetSub2APIVideoModel()
}

func (s *Sub2APIVideoProvider) modelOrID() string {
	if s.model != "" {
		return s.model
	}
	return sub2APIVideoID
}

func (s *Sub2APIVideoProvider) GetVideoTaskStatus(taskID string) (*VideoTaskStatusResponse, error) {
	endpoint := strings.ReplaceAll(config.GetSub2APIVideoStatusEndpoint(), "{id}", url.PathEscape(taskID))
	body, err := sub2APICall("GET", endpoint, nil)
	if err != nil {
		return nil, err
	}
	var response map[string]interface{}
	if err := json.Unmarshal(body, &response); err != nil {
		return nil, fmt.Errorf("解析 Sub2API 视频状态失败: %w", err)
	}
	data := response
	if nested, ok := response["data"].(map[string]interface{}); ok {
		data = nested
	}
	status := strings.ToLower(firstString(data, "status", "state"))
	status = normalizeSub2APIStatus(status)
	if status == "" {
		status = "running"
	}
	result := &VideoTaskStatusResponse{TaskID: firstString(data, "id", "task_id"), Status: status, VideoURL: firstString(data, "video_url", "url", "output_url"), ErrorMessage: firstString(data, "error", "error_message")}
	if result.VideoURL == "" {
		if output, ok := data["output"].(map[string]interface{}); ok {
			result.VideoURL = firstString(output, "url", "video_url")
		}
	}
	if result.TaskID == "" {
		result.TaskID = taskID
	}
	result.RawResponse = response
	return result, nil
}

func sub2APICall(method, endpoint string, payload interface{}) ([]byte, error) {
	base := strings.TrimRight(config.GetSub2APIBaseURL(), "/")
	path := endpoint
	if !strings.HasPrefix(path, "http://") && !strings.HasPrefix(path, "https://") {
		path = base + "/" + strings.TrimLeft(path, "/")
	}
	var body io.Reader
	if payload != nil {
		data, err := json.Marshal(payload)
		if err != nil {
			return nil, err
		}
		body = bytes.NewReader(data)
	}
	req, err := http.NewRequest(method, path, body)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+config.GetSub2APIKey())
	req.Header.Set("Content-Type", "application/json")
	resp, err := (&http.Client{Timeout: 180 * time.Second}).Do(req)
	if err != nil {
		return nil, fmt.Errorf("Sub2API 请求失败: %s", sanitizeHTTPError(err))
	}
	defer resp.Body.Close()
	data, _ := io.ReadAll(resp.Body)
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("Sub2API 请求失败 (状态码 %d): %s", resp.StatusCode, truncateBody(data))
	}
	return data, nil
}

func downloadImageData(imageURL string) (string, string, error) {
	resp, err := (&http.Client{Timeout: 120 * time.Second}).Get(imageURL)
	if err != nil {
		return "", "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return "", "", fmt.Errorf("下载 Sub2API 图片失败 (状态码 %d)", resp.StatusCode)
	}
	data, err := io.ReadAll(resp.Body)
	if err != nil {
		return "", "", err
	}
	mimeType := resp.Header.Get("Content-Type")
	if mimeType == "" {
		mimeType = "image/png"
	}
	return base64.StdEncoding.EncodeToString(data), mimeType, nil
}

func firstString(data map[string]interface{}, keys ...string) string {
	for _, key := range keys {
		if value, ok := data[key].(string); ok && strings.TrimSpace(value) != "" {
			return value
		}
	}
	return ""
}
func normalizeSub2APIStatus(status string) string {
	switch status {
	case "completed", "complete", "success", "succeeded", "done":
		return "succeeded"
	case "failed", "error":
		return "failed"
	case "queued", "pending":
		return "queued"
	case "expired":
		return "expired"
	default:
		return "running"
	}
}
func truncateBody(data []byte) string {
	value := strings.TrimSpace(string(data))
	if len(value) > 500 {
		return value[:500]
	}
	return value
}
