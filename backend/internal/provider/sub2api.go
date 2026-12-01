package provider

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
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
	var response struct {
		Data []struct {
			ID           string          `json:"id"`
			Name         string          `json:"name"`
			DisplayName  string          `json:"display_name"`
			OwnedBy      string          `json:"owned_by"`
			Type         string          `json:"type"`
			Metadata     json.RawMessage `json:"metadata"`
			Capabilities json.RawMessage `json:"capabilities"`
		} `json:"data"`
	}
	type channel struct {
		name    string
		baseURL string
		apiKey  string
	}
	channels := []channel{
		{name: "图片", baseURL: config.GetSub2APIImageBaseURL(), apiKey: config.GetSub2APIImageKey()},
		{name: "视频", baseURL: config.GetSub2APIVideoBaseURL(), apiKey: config.GetSub2APIVideoKey()},
	}
	models := make([]config.ModelConfig, 0)
	seen := make(map[string]bool)
	var channelErrors []error
	for _, current := range channels {
		if current.baseURL == "" || current.apiKey == "" {
			continue
		}
		body, err := sub2APICallWithConfig("GET", "/v1/models", nil, current.baseURL, current.apiKey)
		if err != nil {
			channelErrors = append(channelErrors, fmt.Errorf("%s通道: %w", current.name, err))
			continue
		}
		response.Data = nil
		if err := json.Unmarshal(body, &response); err != nil {
			channelErrors = append(channelErrors, fmt.Errorf("解析 Sub2API %s模型列表失败: %w", current.name, err))
			continue
		}
		for _, item := range response.Data {
			id := strings.TrimSpace(item.ID)
			if id == "" || seen[id] {
				continue
			}
			name := strings.TrimSpace(item.DisplayName)
			if name == "" {
				name = strings.TrimSpace(item.Name)
			}
			if name == "" {
				name = id
			}
			modalities := inferSub2APIModalities(id, name, item.OwnedBy, item.Type, string(item.Metadata), string(item.Capabilities))
			models = append(models, config.ModelConfig{ID: id, Name: name, Provider: "sub2api", Enabled: false, Modalities: modalities})
			seen[id] = true
		}
	}
	if len(models) == 0 && len(channelErrors) > 0 {
		return nil, errors.Join(channelErrors...)
	}
	return models, nil
}

// inferSub2APIModalities provides useful defaults for the admin model selector.
// The admin can still adjust the detected capabilities before saving the catalog.
func inferSub2APIModalities(values ...string) []string {
	text := strings.ToLower(strings.Join(values, " "))
	modalities := []string{"chat"}
	imageHints := []string{"image", "imagen", "seedream", "dall-e", "flux", "nanobanana", "midjourney", "stable-diffusion"}
	videoHints := []string{"video", "veo", "sora", "seedance", "kling", "hailuo", "wan2", "wan-", "按秒", "按条", "video_upstream", "\"seconds\"", "\"text_to_video\""}
	if containsAny(text, imageHints) {
		modalities = append(modalities, "image")
	}
	if containsAny(text, videoHints) {
		modalities = append(modalities, "video")
	}
	return modalities
}

func containsAny(value string, hints []string) bool {
	for _, hint := range hints {
		if strings.Contains(value, hint) {
			return true
		}
	}
	return false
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
	return config.IsSub2APIEnabled() && config.GetSub2APIImageBaseURL() != "" && config.GetSub2APIImageKey() != "" && (s.model != "" || config.GetSub2APIImageModel() != "")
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
	body, err := sub2APICallWithConfig("POST", config.GetSub2APIImageEndpoint(), payload, config.GetSub2APIImageBaseURL(), config.GetSub2APIImageKey())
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
	return config.IsSub2APIEnabled() && config.GetSub2APIVideoBaseURL() != "" && config.GetSub2APIVideoKey() != "" && (s.model != "" || config.GetSub2APIVideoModel() != "")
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
	body, err := sub2APICallWithConfig("POST", config.GetSub2APIVideoEndpoint(), payload, config.GetSub2APIVideoBaseURL(), config.GetSub2APIVideoKey())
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
	body, err := sub2APICallWithConfig("GET", endpoint, nil, config.GetSub2APIVideoBaseURL(), config.GetSub2APIVideoKey())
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
	return sub2APICallWithConfig(method, endpoint, payload, config.GetSub2APIBaseURL(), config.GetSub2APIKey())
}

func sub2APICallWithConfig(method, endpoint string, payload interface{}, baseURL, apiKey string) ([]byte, error) {
	base := strings.TrimRight(strings.TrimSpace(baseURL), "/")
	if base == "" {
		return nil, fmt.Errorf("Sub2API Base URL 未配置")
	}
	parsedBase, err := url.Parse(base)
	if err != nil || (parsedBase.Scheme != "http" && parsedBase.Scheme != "https") || parsedBase.Hostname() == "" || parsedBase.User != nil {
		return nil, fmt.Errorf("Sub2API Base URL 格式无效，必须以 http:// 或 https:// 开头")
	}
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
	req.Header.Set("Authorization", "Bearer "+apiKey)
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
	parsed, err := url.Parse(strings.TrimSpace(imageURL))
	if err != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.Hostname() == "" || parsed.User != nil {
		return "", "", fmt.Errorf("invalid Sub2API image URL")
	}
	if err := validatePublicHost(parsed.Hostname()); err != nil {
		return "", "", err
	}
	client := &http.Client{Timeout: 120 * time.Second, Transport: &http.Transport{DialContext: publicDialContext}, CheckRedirect: func(req *http.Request, via []*http.Request) error {
		if len(via) >= 5 {
			return fmt.Errorf("too many Sub2API image redirects")
		}
		return validatePublicHost(req.URL.Hostname())
	}}
	resp, err := client.Get(parsed.String())
	if err != nil {
		return "", "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return "", "", fmt.Errorf("下载 Sub2API 图片失败 (状态码 %d)", resp.StatusCode)
	}
	const maxImageBytes = 20 << 20
	if resp.ContentLength > maxImageBytes {
		return "", "", fmt.Errorf("Sub2API image exceeds 20 MB limit")
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, maxImageBytes+1))
	if err != nil {
		return "", "", err
	}
	if len(data) == 0 || len(data) > maxImageBytes {
		return "", "", fmt.Errorf("Sub2API image exceeds 20 MB limit")
	}
	mimeType := resp.Header.Get("Content-Type")
	if mimeType == "" {
		mimeType = "image/png"
	} else if !strings.HasPrefix(strings.ToLower(mimeType), "image/") {
		return "", "", fmt.Errorf("Sub2API response is not an image")
	}
	return base64.StdEncoding.EncodeToString(data), mimeType, nil
}

func publicDialContext(ctx context.Context, network, address string) (net.Conn, error) {
	host, port, err := net.SplitHostPort(address)
	if err != nil {
		return nil, err
	}
	ip, err := lookupPublicIP(ctx, host)
	if err != nil {
		return nil, err
	}
	return (&net.Dialer{Timeout: 15 * time.Second}).DialContext(ctx, network, net.JoinHostPort(ip.String(), port))
}

func validatePublicHost(host string) error {
	return validatePublicHostWithContext(context.Background(), host)
}

func validatePublicHostWithContext(ctx context.Context, host string) error {
	_, err := lookupPublicIP(ctx, host)
	return err
}

func lookupPublicIP(ctx context.Context, host string) (net.IP, error) {
	ips, err := net.DefaultResolver.LookupIPAddr(ctx, host)
	if err != nil || len(ips) == 0 {
		return nil, fmt.Errorf("remote host cannot be resolved")
	}
	for _, resolved := range ips {
		ip := resolved.IP
		if ip == nil || !ip.IsGlobalUnicast() || ip.IsPrivate() || ip.IsLoopback() || ip.IsLinkLocalUnicast() || ip.IsLinkLocalMulticast() || ip.IsMulticast() || ip.IsUnspecified() {
			return nil, fmt.Errorf("remote host resolves to a private address")
		}
	}
	return ips[0].IP, nil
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
