// Package client 实现 fw-aidraw 对 ai-draw 外部控制 HTTP API 的通信与本地图片编解码。
package client

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	_ "image/gif"
	_ "image/jpeg"
	_ "image/png"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"
)

const defaultHTTPTimeout = 30 * time.Second

type Envelope struct {
	OK             bool            `json:"ok"`
	Code           string          `json:"code,omitempty"`
	Error          string          `json:"error,omitempty"`
	Version        string          `json:"version,omitempty"`
	CurrentVersion string          `json:"currentVersion,omitempty"`
	Data           json.RawMessage `json:"data,omitempty"`
}

type APIError struct {
	StatusCode     int
	Code           string
	Message        string
	CurrentVersion string
}

func (e *APIError) Error() string {
	if e.CurrentVersion != "" {
		return fmt.Sprintf("%s（currentVersion=%s）", e.Message, e.CurrentVersion)
	}
	return e.Message
}

type UnreachableError struct {
	URL string
	Err error
}

func (e *UnreachableError) Error() string {
	return fmt.Sprintf("无法连接到 ai-draw 外部控制服务（%s）：%v。请先启动 ai-draw 并在「设置 → 外部控制」中开启服务。", e.URL, e.Err)
}

func (e *UnreachableError) Unwrap() error {
	return e.Err
}

type Client struct {
	baseURL string
	apiKey  string
	http    *http.Client
}

func New(baseURL string, apiKey string, timeout time.Duration) *Client {
	if timeout <= 0 {
		timeout = defaultHTTPTimeout
	}
	return &Client{
		baseURL: strings.TrimRight(strings.TrimSpace(baseURL), "/"),
		apiKey:  strings.TrimSpace(apiKey),
		http:    &http.Client{Timeout: timeout},
	}
}

func (c *Client) DoJSON(ctx context.Context, method, path string, body any) (Envelope, error) {
	return c.DoJSONWithTimeout(ctx, method, path, body, 0)
}

func (c *Client) DoJSONWithTimeout(ctx context.Context, method, path string, body any, overrideTimeout time.Duration) (Envelope, error) {
	var reader io.Reader
	if body != nil {
		encoded, err := json.Marshal(body)
		if err != nil {
			return Envelope{}, fmt.Errorf("序列化请求体失败: %w", err)
		}
		reader = bytes.NewReader(encoded)
	}
	target := c.baseURL + path
	req, err := http.NewRequestWithContext(ctx, method, target, reader)
	if err != nil {
		return Envelope{}, fmt.Errorf("构造请求失败: %w", err)
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if c.apiKey != "" {
		req.Header.Set("Authorization", "Bearer "+c.apiKey)
		req.Header.Set("X-API-Key", c.apiKey)
	}

	httpClient := c.http
	if overrideTimeout > 0 {
		httpClient = &http.Client{Timeout: overrideTimeout}
	}
	resp, err := httpClient.Do(req)
	if err != nil {
		if errors.Is(err, context.DeadlineExceeded) || errors.Is(err, context.Canceled) {
			return Envelope{}, fmt.Errorf("请求超时或已取消: %w", err)
		}
		return Envelope{}, &UnreachableError{URL: c.baseURL, Err: err}
	}
	defer func() { _ = resp.Body.Close() }()

	raw, err := io.ReadAll(resp.Body)
	if err != nil {
		return Envelope{}, fmt.Errorf("读取响应失败: %w", err)
	}

	var env Envelope
	if len(bytes.TrimSpace(raw)) > 0 {
		if err := json.Unmarshal(raw, &env); err != nil {
			return Envelope{}, &APIError{
				StatusCode: resp.StatusCode,
				Code:       "INVALID_RESPONSE",
				Message:    fmt.Sprintf("服务端返回非 JSON 响应（HTTP %d）", resp.StatusCode),
			}
		}
	}
	if resp.StatusCode >= 400 || !env.OK {
		msg := strings.TrimSpace(env.Error)
		if msg == "" {
			msg = fmt.Sprintf("请求失败（HTTP %d）", resp.StatusCode)
		}
		return env, &APIError{
			StatusCode:     resp.StatusCode,
			Code:           env.Code,
			Message:        msg,
			CurrentVersion: env.CurrentVersion,
		}
	}
	return env, nil
}

type ImagePayload struct {
	Name    string `json:"name"`
	DataURL string `json:"dataUrl"`
	Mime    string `json:"mime"`
	Width   int    `json:"width"`
	Height  int    `json:"height"`
}

func ReadImageFile(filePath string) (ImagePayload, error) {
	raw, err := os.ReadFile(filePath)
	if err != nil {
		return ImagePayload{}, fmt.Errorf("读取图片文件失败: %w", err)
	}
	mime := detectImageMime(raw)
	if mime == "" {
		return ImagePayload{}, fmt.Errorf("不支持的图片文件或内容损坏: %s", filePath)
	}
	w, h := detectImageDimensions(raw, mime)
	return ImagePayload{
		Name:    filepath.Base(filePath),
		DataURL: fmt.Sprintf("data:%s;base64,%s", mime, base64.StdEncoding.EncodeToString(raw)),
		Mime:    mime,
		Width:   w,
		Height:  h,
	}, nil
}

func WriteDataURLToFile(dataURL string, targetPath string) error {
	trimmed := strings.TrimSpace(dataURL)
	if idx := strings.Index(trimmed, ";base64,"); idx >= 0 {
		trimmed = trimmed[idx+len(";base64,"):]
	}
	raw, err := base64.StdEncoding.DecodeString(trimmed)
	if err != nil {
		return fmt.Errorf("解码图片 base64 失败: %w", err)
	}
	if dir := filepath.Dir(targetPath); dir != "" && dir != "." {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return fmt.Errorf("创建目标目录失败: %w", err)
		}
	}
	return os.WriteFile(targetPath, raw, 0o644)
}

func detectImageMime(raw []byte) string {
	if len(raw) >= 8 && string(raw[:8]) == "\x89PNG\r\n\x1a\n" {
		return "image/png"
	}
	if len(raw) >= 3 && raw[0] == 0xff && raw[1] == 0xd8 && raw[2] == 0xff {
		return "image/jpeg"
	}
	if len(raw) >= 12 && string(raw[:4]) == "RIFF" && string(raw[8:12]) == "WEBP" {
		return "image/webp"
	}
	if len(raw) >= 6 && (string(raw[:6]) == "GIF87a" || string(raw[:6]) == "GIF89a") {
		return "image/gif"
	}
	return ""
}

func detectImageDimensions(raw []byte, mime string) (int, int) {
	if mime == "image/webp" {
		return detectWebPDimensions(raw)
	}
	cfg, _, err := image.DecodeConfig(bytes.NewReader(raw))
	if err != nil {
		return 0, 0
	}
	return cfg.Width, cfg.Height
}

func detectWebPDimensions(raw []byte) (int, int) {
	if len(raw) < 30 {
		return 0, 0
	}
	chunk := string(raw[12:16])
	switch chunk {
	case "VP8X":
		w := 1 + int(raw[24]) + int(raw[25])<<8 + int(raw[26])<<16
		h := 1 + int(raw[27]) + int(raw[28])<<8 + int(raw[29])<<16
		return w, h
	case "VP8L":
		bits := uint32(raw[21]) | uint32(raw[22])<<8 | uint32(raw[23])<<16 | uint32(raw[24])<<24
		return int(bits&0x3fff) + 1, int((bits>>14)&0x3fff) + 1
	case "VP8 ":
		w := int(uint16(raw[26])|uint16(raw[27])<<8) & 0x3fff
		h := int(uint16(raw[28])|uint16(raw[29])<<8) & 0x3fff
		return w, h
	default:
		return 0, 0
	}
}
