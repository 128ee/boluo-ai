package storage

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/base64"
	"encoding/hex"
	"fmt"
	"io"
	"log"
	"mime"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/aliyun/aliyun-oss-go-sdk/oss"
	"google-ai-proxy/internal/config"
)

var client *oss.Client
var bucket *oss.Bucket
var bucketName string
var publicDomain string
var localStorageEnabled bool
var localStorageRoot string

const (
	maxStoredImageBytes = 20 << 20
	maxStoredVideoBytes = 512 << 20
)

// InitOSS initializes the Aliyun OSS client using environment variable credentials
func InitOSS() error {
	endpoint := config.GetOSSEndpoint()
	region := config.GetOSSRegion()
	bucketNameEnv := config.GetOSSBucketName()
	publicDomainEnv := config.GetOSSPublicDomain() // Optional: custom domain for public URLs

	if endpoint == "" || region == "" || bucketNameEnv == "" {
		return initLocalStorage()
	}

	bucketName = bucketNameEnv

	// Clean up publicDomain - remove any protocol prefix
	publicDomain = publicDomainEnv
	if publicDomain != "" {
		publicDomain = strings.TrimPrefix(publicDomain, "https://")
		publicDomain = strings.TrimPrefix(publicDomain, "http://")
		publicDomain = strings.TrimRight(publicDomain, "/")
	}

	// Get credentials from environment variables
	accessKeyID := config.GetOSSAccessKeyID()
	accessKeySecret := config.GetOSSAccessKeySecret()

	if accessKeyID == "" || accessKeySecret == "" {
		return initLocalStorage()
	}

	// Create OSS client with credentials and endpoint
	var err error
	client, err = oss.New(endpoint, accessKeyID, accessKeySecret)
	if err != nil {
		return fmt.Errorf("初始化 OSS 客户端失败: %v", err)
	}

	bucket, err = client.Bucket(bucketName)
	if err != nil {
		return fmt.Errorf("获取 OSS bucket 失败: %v", err)
	}

	log.Printf("OSS 初始化成功: bucket=%s, region=%s, endpoint=%s", bucketName, region, endpoint)
	localStorageEnabled = false
	return nil
}

func initLocalStorage() error {
	root := strings.TrimSpace(os.Getenv("LOCAL_STORAGE_DIR"))
	if root == "" {
		if _, err := os.Stat("/www/wwwroot/xiaoye-ai"); err == nil {
			root = "/www/wwwroot/xiaoye-ai/uploads"
		} else {
			root = filepath.Join(os.TempDir(), "xiaoye-ai-uploads")
		}
	}
	if err := os.MkdirAll(root, 0o755); err != nil {
		return fmt.Errorf("初始化本地存储失败: %v", err)
	}
	client = nil
	bucket = nil
	localStorageRoot = root
	localStorageEnabled = true
	log.Printf("OSS 未配置，已启用本地文件存储: %s", root)
	return nil
}

// buildPublicURL builds the public accessible URL for an object
func buildPublicURL(objectKey string) string {
	// If custom domain is configured, use it
	if publicDomain != "" {
		return fmt.Sprintf("https://%s/%s", publicDomain, objectKey)
	}

	// Otherwise build from bucket and endpoint
	// Endpoint format: oss-cn-hangzhou.aliyuncs.com
	// URL should be: https://bucket.oss-cn-hangzhou.aliyuncs.com/objectKey
	endpoint := config.GetOSSEndpoint()
	if endpoint != "" && !strings.HasPrefix(endpoint, "https://") && !strings.HasPrefix(endpoint, "http://") {
		return fmt.Sprintf("https://%s.%s/%s", bucketName, endpoint, objectKey)
	}

	// If endpoint has protocol, strip it and build URL
	cleanEndpoint := strings.TrimPrefix(endpoint, "https://")
	cleanEndpoint = strings.TrimPrefix(cleanEndpoint, "http://")
	return fmt.Sprintf("https://%s.%s/%s", bucketName, cleanEndpoint, objectKey)
}

// UploadImageData uploads image data (binary) to OSS
// imageData: binary image data
// licenseID: user license ID
// directory: target directory (e.g., "banana" or "useredit")
// returns: public URL of the uploaded image
func UploadImageData(imageData []byte, licenseID string, directory string) (string, error) {
	if bucket == nil {
		if localStorageEnabled {
			if len(imageData) == 0 || len(imageData) > maxStoredImageBytes {
				return "", fmt.Errorf("图片大小无效或超过 20 MB 限制")
			}
			return uploadLocalData(imageData, directory, ".png")
		}
		return "", fmt.Errorf("OSS 客户端未初始化")
	}
	if len(imageData) == 0 || len(imageData) > maxStoredImageBytes {
		return "", fmt.Errorf("图片大小无效或超过 20 MB 限制")
	}

	// Generate unique filename with random suffix to prevent collision
	timestamp := time.Now().UnixNano() / 1e6 // milliseconds
	randBytes := make([]byte, 4)
	rand.Read(randBytes)
	objectKey := fmt.Sprintf("%s/%d_%s.png", directory, timestamp, hex.EncodeToString(randBytes))

	// Upload to OSS
	err := bucket.PutObject(objectKey, bytes.NewReader(imageData))
	if err != nil {
		log.Printf("上传图像到 OSS 失败 [用户:%s]: %v", licenseID, err)
		return "", fmt.Errorf("上传失败: %v", err)
	}

	// Get public URL
	publicURL := buildPublicURL(objectKey)
	log.Printf("图像上传成功: %s -> %s", objectKey, publicURL)
	return publicURL, nil
}

// UploadBase64Image uploads base64 encoded image to OSS
// base64Data: base64 encoded image data
// licenseID: user license ID
// directory: target directory (e.g., "banana" or "useredit")
// returns: public URL of the uploaded image
func UploadBase64Image(base64Data string, licenseID string, directory string) (string, error) {
	if bucket == nil && !localStorageEnabled {
		return "", fmt.Errorf("OSS 客户端未初始化")
	}
	// Reject obviously oversized payloads before allocating the decoded buffer.
	if len(strings.TrimSpace(base64Data)) > ((maxStoredImageBytes+2)/3)*4+16 {
		return "", fmt.Errorf("图片超过 20 MB 限制")
	}

	// Decode base64 to binary
	imageData, err := base64.StdEncoding.DecodeString(base64Data)
	if err != nil {
		log.Printf("解码 base64 图像失败 [用户:%s]: %v", licenseID, err)
		return "", fmt.Errorf("解码失败: %v", err)
	}

	// Upload using the same method
	return UploadImageData(imageData, licenseID, directory)
}

// UploadVideoData uploads video binary data to OSS and returns public URL.
func UploadVideoData(videoData []byte, userID string, extension string) (string, error) {
	if bucket == nil {
		if localStorageEnabled {
			return uploadLocalData(videoData, "userupload/videos/"+userID, extension)
		}
		return "", fmt.Errorf("OSS client is not initialized")
	}
	if len(videoData) == 0 {
		return "", fmt.Errorf("video data is empty")
	}
	if len(videoData) > maxStoredVideoBytes {
		return "", fmt.Errorf("video data exceeds 512 MB limit")
	}

	ext := strings.ToLower(strings.TrimSpace(extension))
	if ext == "" {
		ext = ".mp4"
	}
	if !strings.HasPrefix(ext, ".") {
		ext = "." + ext
	}

	timestamp := time.Now().UnixNano() / 1e6
	randBytes := make([]byte, 4)
	rand.Read(randBytes)
	objectKey := fmt.Sprintf("userupload/videos/%s/%d_%s%s", userID, timestamp, hex.EncodeToString(randBytes), ext)

	contentType := mime.TypeByExtension(ext)
	if contentType == "" {
		contentType = "video/mp4"
	}

	err := bucket.PutObject(objectKey, bytes.NewReader(videoData), oss.ContentType(contentType))
	if err != nil {
		log.Printf("upload video to OSS failed [user:%s]: %v", userID, err)
		return "", fmt.Errorf("upload failed: %v", err)
	}

	publicURL := buildPublicURL(objectKey)
	log.Printf("video upload success: %s -> %s (size: %d bytes)", objectKey, publicURL, len(videoData))
	return publicURL, nil
}

func uploadLocalData(data []byte, directory string, extension string) (string, error) {
	if len(data) == 0 {
		return "", fmt.Errorf("文件内容为空")
	}
	if len(data) > maxStoredVideoBytes {
		return "", fmt.Errorf("文件超过大小限制")
	}
	ext := strings.ToLower(strings.TrimSpace(extension))
	if ext == "" {
		ext = ".bin"
	}
	if !strings.HasPrefix(ext, ".") {
		ext = "." + ext
	}
	timestamp := time.Now().UnixNano() / 1e6
	randBytes := make([]byte, 4)
	_, _ = rand.Read(randBytes)
	directory = strings.Trim(directory, "/\\")
	if directory == "" {
		directory = "files"
	}
	objectKey := fmt.Sprintf("%s/%d_%s%s", directory, timestamp, hex.EncodeToString(randBytes), ext)
	path := filepath.Join(localStorageRoot, filepath.FromSlash(objectKey))
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return "", fmt.Errorf("创建本地存储目录失败: %v", err)
	}
	if err := os.WriteFile(path, data, 0o644); err != nil {
		return "", fmt.Errorf("写入本地文件失败: %v", err)
	}
	return "/uploads/" + strings.ReplaceAll(objectKey, "\\", "/"), nil
}

// DownloadAndUploadVideo 下载视频并上传到OSS
// videoURL: 原始视频URL
// userID: 用户ID
// headers: 可选的请求头（如 Google API 需要 x-goog-api-key）
// returns: OSS上的永久URL
func DownloadAndUploadVideo(videoURL string, userID string, headers ...map[string]string) (string, error) {
	if bucket == nil && !localStorageEnabled {
		return "", fmt.Errorf("OSS 客户端未初始化")
	}
	parsed, err := url.Parse(strings.TrimSpace(videoURL))
	if err != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.Hostname() == "" || parsed.User != nil {
		return "", fmt.Errorf("invalid video URL")
	}
	if err := validatePublicHost(parsed.Hostname()); err != nil {
		return "", err
	}
	log.Printf("downloading video: %s", parsed.String())
	// 下载视频（Google 等需要代理的 URL 自动走代理）
	transport := &http.Transport{DialContext: publicDialContext}
	client := &http.Client{Timeout: 300 * time.Second, Transport: transport, CheckRedirect: func(req *http.Request, via []*http.Request) error {
		if len(via) >= 5 {
			return fmt.Errorf("too many video download redirects")
		}
		return validatePublicHost(req.URL.Hostname())
	}}
	if proxy := os.Getenv("HTTP_PROXY"); proxy != "" {
		if proxyURL, err := url.Parse(proxy); err == nil {
			client.Transport = &http.Transport{Proxy: http.ProxyURL(proxyURL), DialContext: publicDialContext}
		}
	}
	req, err := http.NewRequest("GET", parsed.String(), nil)
	if err != nil {
		return "", fmt.Errorf("创建下载请求失败: %v", err)
	}
	if len(headers) > 0 {
		for k, v := range headers[0] {
			req.Header.Set(k, v)
		}
	}
	resp, err := client.Do(req)
	if err != nil {
		log.Printf("下载视频失败 [用户:%s]: %v", userID, err)
		return "", fmt.Errorf("下载视频失败: %v", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("下载视频失败: HTTP %d", resp.StatusCode)
	}

	// 读取视频数据
	if resp.ContentLength > maxStoredVideoBytes {
		return "", fmt.Errorf("downloaded video exceeds 512 MB limit")
	}
	videoData, err := io.ReadAll(io.LimitReader(resp.Body, maxStoredVideoBytes+1))
	if err != nil {
		log.Printf("读取视频数据失败 [用户:%s]: %v", userID, err)
		return "", fmt.Errorf("读取视频数据失败: %v", err)
	}
	if len(videoData) == 0 || len(videoData) > maxStoredVideoBytes {
		return "", fmt.Errorf("downloaded video exceeds 512 MB limit")
	}
	if localStorageEnabled {
		return uploadLocalData(videoData, "videos/"+userID, ".mp4")
	}

	// 生成唯一文件名（含随机后缀防碰撞）
	timestamp := time.Now().UnixNano() / 1e6
	randBytes := make([]byte, 4)
	rand.Read(randBytes)
	objectKey := fmt.Sprintf("videos/%s/%d_%s.mp4", userID, timestamp, hex.EncodeToString(randBytes))

	// 上传到OSS
	err = bucket.PutObject(objectKey, bytes.NewReader(videoData))
	if err != nil {
		log.Printf("上传视频到 OSS 失败 [用户:%s]: %v", userID, err)
		return "", fmt.Errorf("上传视频失败: %v", err)
	}

	// 获取公开URL
	publicURL := buildPublicURL(objectKey)
	log.Printf("视频上传成功: %s -> %s (大小: %d bytes)", objectKey, publicURL, len(videoData))
	return publicURL, nil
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
	_, err := lookupPublicIP(context.Background(), host)
	return err
}

func lookupPublicIP(ctx context.Context, host string) (net.IP, error) {
	ips, err := net.DefaultResolver.LookupIPAddr(ctx, host)
	if err != nil || len(ips) == 0 {
		return nil, fmt.Errorf("remote host cannot be resolved")
	}
	for _, resolved := range ips {
		if !isPublicIP(resolved.IP) {
			return nil, fmt.Errorf("remote host resolves to a private address")
		}
	}
	return ips[0].IP, nil
}

func isPublicIP(ip net.IP) bool {
	if ip == nil || !ip.IsGlobalUnicast() || ip.IsPrivate() || ip.IsLoopback() || ip.IsLinkLocalUnicast() || ip.IsLinkLocalMulticast() || ip.IsMulticast() || ip.IsUnspecified() {
		return false
	}
	for _, cidr := range []string{"100.64.0.0/10", "192.0.0.0/24", "192.0.2.0/24", "198.18.0.0/15", "198.51.100.0/24", "203.0.113.0/24", "240.0.0.0/4", "2001:db8::/32"} {
		_, subnet, _ := net.ParseCIDR(cidr)
		if subnet.Contains(ip) {
			return false
		}
	}
	return true
}
