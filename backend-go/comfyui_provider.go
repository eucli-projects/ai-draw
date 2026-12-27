package main

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"net/url"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/gorilla/websocket"
)

const (
	comfyDefaultTimeoutSec = 300
	comfyPingTimeout       = 8 * time.Second
	comfyObjectInfoTimeout = 20 * time.Second
	comfyInterruptTimeout  = 3 * time.Second
	comfyPollInterval      = 1200 * time.Millisecond
)

type comfyProgressFunc func(message string, progress *float64)

type comfyPingResult struct {
	OK             bool   `json:"ok"`
	LatencyMs      int64  `json:"latencyMs"`
	ComfyVersion   string `json:"comfyVersion,omitempty"`
	DeviceName     string `json:"deviceName,omitempty"`
	VRAMTotalBytes int64  `json:"vramTotalBytes,omitempty"`
	VRAMFreeBytes  int64  `json:"vramFreeBytes,omitempty"`
	QueueRemaining int    `json:"queueRemaining"`
	Message        string `json:"message,omitempty"`
}

type comfyObjectInfoResult struct {
	ObjectInfo     map[string]any `json:"objectInfo"`
	TotalNodeTypes int            `json:"totalNodeTypes"`
}

type comfyUIProvider struct {
	httpClient *http.Client
}

func newComfyUIProvider(client *http.Client) *comfyUIProvider {
	if client == nil {
		client = &http.Client{}
	}
	return &comfyUIProvider{httpClient: client}
}

func normalizeComfyBaseURL(raw string) (string, error) {
	trimmed := strings.TrimRight(strings.TrimSpace(raw), "/")
	if trimmed == "" {
		return "", newDirectError(errorBadRequest, "ComfyUI 服务地址为空")
	}
	parsed, err := url.Parse(trimmed)
	if err != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") || strings.TrimSpace(parsed.Host) == "" {
		return "", newDirectError(errorBadRequest, "ComfyUI 服务地址格式无效，请填写 http:// 或 https:// 地址")
	}
	return trimmed, nil
}

func applyComfyAuthHeaders(h http.Header, apiKey string) {
	key := strings.TrimSpace(apiKey)
	if key == "" {
		return
	}
	h.Set("Authorization", "Bearer "+key)
	h.Set("X-API-Key", key)
}

func (p *comfyUIProvider) ping(ctx context.Context, cfg comfyProviderConfig) (comfyPingResult, error) {
	baseURL, err := normalizeComfyBaseURL(cfg.BaseURL)
	if err != nil {
		return comfyPingResult{}, err
	}
	pingCtx, cancel := context.WithTimeout(ctx, comfyPingTimeout)
	defer cancel()

	started := time.Now()
	body, status, err := p.doJSONGet(pingCtx, baseURL+"/system_stats", cfg.APIKey)
	latency := time.Since(started).Milliseconds()
	if err != nil {
		return comfyPingResult{OK: false, LatencyMs: latency, Message: fmt.Sprintf("连接 ComfyUI 失败：%v", err)}, nil
	}
	if status < 200 || status >= 300 {
		return comfyPingResult{OK: false, LatencyMs: latency, Message: fmt.Sprintf("ComfyUI 返回状态码 %d", status)}, nil
	}

	res := parseComfySystemStats(body)
	res.OK = true
	res.LatencyMs = latency
	res.QueueRemaining = p.fetchQueueRemaining(pingCtx, baseURL, cfg.APIKey)
	return res, nil
}

func parseComfySystemStats(body []byte) comfyPingResult {
	var payload struct {
		System struct {
			ComfyUIVersion string `json:"comfyui_version"`
		} `json:"system"`
		Devices []struct {
			Name      string `json:"name"`
			VRAMTotal int64  `json:"vram_total"`
			VRAMFree  int64  `json:"vram_free"`
		} `json:"devices"`
	}
	res := comfyPingResult{}
	if json.Unmarshal(body, &payload) != nil {
		return res
	}
	res.ComfyVersion = strings.TrimSpace(payload.System.ComfyUIVersion)
	if len(payload.Devices) > 0 {
		res.DeviceName = strings.TrimSpace(payload.Devices[0].Name)
		res.VRAMTotalBytes = payload.Devices[0].VRAMTotal
		res.VRAMFreeBytes = payload.Devices[0].VRAMFree
	}
	return res
}

func (p *comfyUIProvider) fetchQueueRemaining(ctx context.Context, baseURL string, apiKey string) int {
	body, status, err := p.doJSONGet(ctx, baseURL+"/queue", apiKey)
	if err != nil || status < 200 || status >= 300 {
		return 0
	}
	var payload struct {
		QueueRunning []any `json:"queue_running"`
		QueuePending []any `json:"queue_pending"`
	}
	if json.Unmarshal(body, &payload) != nil {
		return 0
	}
	return len(payload.QueueRunning) + len(payload.QueuePending)
}

func (p *comfyUIProvider) fetchObjectInfo(ctx context.Context, cfg comfyProviderConfig, nodeTypes []string) (comfyObjectInfoResult, error) {
	baseURL, err := normalizeComfyBaseURL(cfg.BaseURL)
	if err != nil {
		return comfyObjectInfoResult{}, err
	}
	fetchCtx, cancel := context.WithTimeout(ctx, comfyObjectInfoTimeout)
	defer cancel()

	body, status, err := p.doJSONGet(fetchCtx, baseURL+"/object_info", cfg.APIKey)
	if err != nil {
		return comfyObjectInfoResult{}, newDirectError(errorUpstreamFailed, fmt.Sprintf("拉取节点说明书失败：%v", err))
	}
	if status < 200 || status >= 300 {
		return comfyObjectInfoResult{}, newDirectError(errorUpstreamFailed, fmt.Sprintf("拉取节点说明书失败（HTTP %d）", status))
	}
	var all map[string]any
	if err := json.Unmarshal(body, &all); err != nil {
		return comfyObjectInfoResult{}, newDirectError(errorUpstreamFailed, "解析 ComfyUI 节点说明书失败")
	}
	total := len(all)
	if len(nodeTypes) == 0 {
		return comfyObjectInfoResult{ObjectInfo: all, TotalNodeTypes: total}, nil
	}
	filtered := make(map[string]any, len(nodeTypes))
	for _, nt := range nodeTypes {
		key := strings.TrimSpace(nt)
		if key == "" {
			continue
		}
		if schema, ok := all[key]; ok {
			filtered[key] = schema
		}
	}
	return comfyObjectInfoResult{ObjectInfo: filtered, TotalNodeTypes: total}, nil
}

func (p *comfyUIProvider) generate(ctx context.Context, taskID string, req createComfyGenerationRequest, onProgress comfyProgressFunc) (imageGenerationResult, error) {
	baseURL, err := normalizeComfyBaseURL(req.Provider.BaseURL)
	if err != nil {
		return imageGenerationResult{}, err
	}
	if len(req.PromptPayload) == 0 {
		return imageGenerationResult{}, newDirectError(errorBadRequest, "ComfyUI 工作流节点为空")
	}

	timeoutSec := clampInt(req.RequestTimeoutSec, 5, 3600, comfyDefaultTimeoutSec)
	runCtx, cancel := context.WithTimeout(ctx, time.Duration(timeoutSec)*time.Second)
	defer cancel()

	promptCopy, err := deepCloneMap(req.PromptPayload)
	if err != nil {
		return imageGenerationResult{}, newDirectError(errorBadRequest, "克隆工作流参数失败")
	}

	if err := p.uploadInputs(runCtx, baseURL, req.Provider.APIKey, promptCopy, req.UploadImages, onProgress); err != nil {
		return imageGenerationResult{}, err
	}

	clientID := generationID("aidraw")
	wsDoneCh, wsErrCh, closeWS := p.startProgressWS(runCtx, baseURL, req.Provider.APIKey, clientID, onProgress)
	defer closeWS()

	emitComfyProgress(onProgress, "正在提交工作流到 ComfyUI…", nil)
	promptID, debugRec, err := p.submitPrompt(runCtx, taskID, baseURL, req, promptCopy, clientID, timeoutSec)
	if err != nil {
		return imageGenerationResult{}, err
	}

	if err := p.waitForCompletion(runCtx, baseURL, req.Provider.APIKey, promptID, wsDoneCh, wsErrCh); err != nil {
		if errors.Is(ctx.Err(), context.Canceled) || errors.Is(runCtx.Err(), context.Canceled) {
			p.bestEffortInterrupt(baseURL, req.Provider.APIKey, promptID)
		}
		return imageGenerationResult{}, providerError{Message: err.Error(), Debug: debugRec}
	}

	emitComfyProgress(onProgress, "生成完成，正在拉取高清原图…", float64Ptr(0.95))
	outputs, err := p.downloadPromptOutputs(runCtx, baseURL, req.Provider.APIKey, promptID)
	if err != nil {
		return imageGenerationResult{}, providerError{Message: err.Error(), Debug: debugRec}
	}
	if len(outputs) == 0 {
		return imageGenerationResult{}, providerError{
			Message: "ComfyUI 执行完成，但未检测到图片输出（请确认工作流包含 SaveImage 或 PreviewImage 节点）",
			Debug:   debugRec,
		}
	}

	return imageGenerationResult{
		ImageDataURL: outputs[0].DataURL,
		ComfyOutputs: outputs,
		Debug:        debugRec,
	}, nil
}

func (p *comfyUIProvider) uploadInputs(
	ctx context.Context,
	baseURL string,
	apiKey string,
	promptCopy map[string]any,
	uploads []comfyUploadImageInput,
	onProgress comfyProgressFunc,
) error {
	for i, item := range uploads {
		if strings.TrimSpace(item.DataURL) == "" {
			continue
		}
		emitComfyProgress(onProgress, fmt.Sprintf("正在上传输入图片 (%d/%d)…", i+1, len(uploads)), nil)
		uploadedRef, err := p.uploadOneImage(ctx, baseURL, apiKey, item)
		if err != nil {
			return err
		}
		injectComfyInputValue(promptCopy, item.NodeID, item.InputName, uploadedRef)
	}
	return nil
}

func (p *comfyUIProvider) uploadOneImage(ctx context.Context, baseURL string, apiKey string, item comfyUploadImageInput) (string, error) {
	mimeType, rawBytes, err := normalizeImageInput(item.DataURL)
	if err != nil {
		return "", err
	}
	fileName := sanitizeImageFileName(item.Name, extFromMime(mimeType))

	var body bytes.Buffer
	writer := multipart.NewWriter(&body)
	part, err := writer.CreateFormFile("image", fileName)
	if err != nil {
		return "", err
	}
	if _, err := part.Write(rawBytes); err != nil {
		return "", err
	}
	if err := writer.WriteField("overwrite", "true"); err != nil {
		return "", err
	}
	if err := writer.WriteField("type", "input"); err != nil {
		return "", err
	}
	if err := writer.Close(); err != nil {
		return "", err
	}

	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, baseURL+"/upload/image", &body)
	if err != nil {
		return "", err
	}
	httpReq.Header.Set("Content-Type", writer.FormDataContentType())
	applyComfyAuthHeaders(httpReq.Header, apiKey)

	resp, err := p.httpClient.Do(httpReq)
	if err != nil {
		return "", newDirectError(errorUpstreamFailed, fmt.Sprintf("上传输入图片失败：%v", err))
	}
	defer func() { _ = resp.Body.Close() }()
	respBody, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return "", newDirectError(errorUpstreamFailed, fmt.Sprintf("上传输入图片失败（HTTP %d）", resp.StatusCode))
	}
	var parsed struct {
		Name      string `json:"name"`
		Subfolder string `json:"subfolder"`
	}
	if err := json.Unmarshal(respBody, &parsed); err != nil || strings.TrimSpace(parsed.Name) == "" {
		return "", newDirectError(errorUpstreamFailed, "ComfyUI 上传接口未返回有效文件名")
	}
	if sub := strings.Trim(strings.TrimSpace(parsed.Subfolder), "/\\"); sub != "" {
		return sub + "/" + parsed.Name, nil
	}
	return parsed.Name, nil
}

func (p *comfyUIProvider) submitPrompt(
	ctx context.Context,
	taskID string,
	baseURL string,
	req createComfyGenerationRequest,
	promptCopy map[string]any,
	clientID string,
	timeoutSec int,
) (string, *generationDebugRecord, error) {
	envelope := map[string]any{
		"prompt":    promptCopy,
		"client_id": clientID,
	}
	encoded, err := json.Marshal(envelope)
	if err != nil {
		return "", nil, err
	}

	targetURL := baseURL + "/prompt"
	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, targetURL, bytes.NewReader(encoded))
	if err != nil {
		return "", nil, err
	}
	httpReq.Header.Set("Content-Type", "application/json")
	applyComfyAuthHeaders(httpReq.Header, req.Provider.APIKey)

	var debugRec *generationDebugRecord
	if req.DebugMode {
		now := nowMs()
		debugRec = &generationDebugRecord{
			TaskID:       taskID,
			Mode:         generationModeComfyUI,
			ProviderID:   req.Provider.ID,
			ProviderName: req.Provider.Name,
			Model:        req.WorkflowName,
			ProtocolKind: protocolKindComfyUI,
			CreatedAt:    now,
			UpdatedAt:    now,
			Request: generationDebugRequest{
				Method:      http.MethodPost,
				URL:         targetURL,
				Headers:     map[string]string{"Content-Type": "application/json"},
				BodySummary: fmt.Sprintf("ComfyUI workflow (%d nodes)", len(promptCopy)),
				TimeoutMs:   int64(timeoutSec) * 1000,
			},
			AttemptCount: 1,
		}
	}

	resp, err := p.httpClient.Do(httpReq)
	if err != nil {
		if debugRec != nil {
			debugRec.Response.ErrorText = err.Error()
			debugRec.UpdatedAt = nowMs()
		}
		return "", debugRec, providerError{Message: fmt.Sprintf("连接 ComfyUI 失败：%v", err), Debug: debugRec}
	}
	defer func() { _ = resp.Body.Close() }()
	respBody, _ := io.ReadAll(io.LimitReader(resp.Body, 2<<20))
	if debugRec != nil {
		status := resp.StatusCode
		debugRec.Response.Status = &status
		debugRec.Response.BodyText, _ = truncateDebugText(string(respBody))
		debugRec.UpdatedAt = nowMs()
	}

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		msg := extractComfyPromptError(respBody, resp.StatusCode)
		return "", debugRec, providerError{Message: msg, Debug: debugRec}
	}

	var parsed struct {
		PromptID   string         `json:"prompt_id"`
		Error      any            `json:"error"`
		NodeErrors map[string]any `json:"node_errors"`
	}
	if err := json.Unmarshal(respBody, &parsed); err != nil {
		return "", debugRec, providerError{Message: "解析 ComfyUI 提交响应失败", Debug: debugRec}
	}
	if len(parsed.NodeErrors) > 0 || parsed.PromptID == "" {
		msg := extractComfyPromptError(respBody, resp.StatusCode)
		return "", debugRec, providerError{Message: msg, Debug: debugRec}
	}
	return parsed.PromptID, debugRec, nil
}

func (p *comfyUIProvider) startProgressWS(
	ctx context.Context,
	baseURL string,
	apiKey string,
	clientID string,
	onProgress comfyProgressFunc,
) (<-chan string, <-chan string, func()) {
	doneCh := make(chan string, 4)
	errCh := make(chan string, 2)

	wsURL, err := buildComfyWSURL(baseURL, clientID)
	if err != nil {
		return doneCh, errCh, func() {}
	}
	header := http.Header{}
	applyComfyAuthHeaders(header, apiKey)

	dialer := websocket.Dialer{HandshakeTimeout: 4 * time.Second}
	conn, resp, err := dialer.DialContext(ctx, wsURL, header)
	if resp != nil && resp.Body != nil {
		_ = resp.Body.Close()
	}
	if err != nil {
		return doneCh, errCh, func() {}
	}

	var closeOnce sync.Once
	closeFn := func() {
		closeOnce.Do(func() { _ = conn.Close() })
	}

	go func() {
		defer closeFn()
		for {
			msgType, payload, readErr := conn.ReadMessage()
			if readErr != nil {
				return
			}
			if msgType != websocket.TextMessage {
				continue
			}
			handleComfyWSFrame(payload, onProgress, doneCh, errCh)
		}
	}()

	return doneCh, errCh, closeFn
}

func handleComfyWSFrame(payload []byte, onProgress comfyProgressFunc, doneCh chan<- string, errCh chan<- string) {
	var frame struct {
		Type string          `json:"type"`
		Data json.RawMessage `json:"data"`
	}
	if json.Unmarshal(payload, &frame) != nil {
		return
	}
	switch frame.Type {
	case "progress":
		var data struct {
			Value float64 `json:"value"`
			Max   float64 `json:"max"`
			Node  string  `json:"node"`
		}
		if json.Unmarshal(frame.Data, &data) == nil && data.Max > 0 {
			ratio := data.Value / data.Max
			if ratio > 0.94 {
				ratio = 0.94
			}
			emitComfyProgress(onProgress, fmt.Sprintf("正在采样执行（%.0f / %.0f）…", data.Value, data.Max), &ratio)
		}
	case "executing":
		var data struct {
			Node     *string `json:"node"`
			PromptID string  `json:"prompt_id"`
		}
		if json.Unmarshal(frame.Data, &data) != nil {
			return
		}
		if data.Node == nil && data.PromptID != "" {
			select {
			case doneCh <- data.PromptID:
			default:
			}
		} else if data.Node != nil && *data.Node != "" {
			emitComfyProgress(onProgress, fmt.Sprintf("正在运行节点 #%s…", *data.Node), nil)
		}
	case "execution_error":
		var data struct {
			ExceptionMessage string `json:"exception_message"`
			NodeType         string `json:"node_type"`
		}
		if json.Unmarshal(frame.Data, &data) == nil {
			msg := strings.TrimSpace(data.ExceptionMessage)
			if msg == "" {
				msg = "ComfyUI 执行出错"
			}
			if data.NodeType != "" {
				msg = fmt.Sprintf("节点 %s 执行出错：%s", data.NodeType, msg)
			}
			select {
			case errCh <- msg:
			default:
			}
		}
	}
}

func (p *comfyUIProvider) waitForCompletion(
	ctx context.Context,
	baseURL string,
	apiKey string,
	promptID string,
	wsDoneCh <-chan string,
	wsErrCh <-chan string,
) error {
	ticker := time.NewTicker(comfyPollInterval)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case errMsg := <-wsErrCh:
			return errors.New(errMsg)
		case finishedID := <-wsDoneCh:
			if finishedID == promptID {
				return nil
			}
		case <-ticker.C:
			done, histErr := p.checkHistoryDone(ctx, baseURL, apiKey, promptID)
			if histErr != nil {
				return histErr
			}
			if done {
				return nil
			}
		}
	}
}

func (p *comfyUIProvider) checkHistoryDone(ctx context.Context, baseURL string, apiKey string, promptID string) (bool, error) {
	body, status, getErr := p.doJSONGet(ctx, baseURL+"/history/"+url.PathEscape(promptID), apiKey)
	if getErr != nil || status < 200 || status >= 300 {
		return false, nil //nolint:nilerr // transient poll errors retry on next tick
	}
	var raw map[string]struct {
		Status struct {
			StatusStr string `json:"status_str"`
			Completed bool   `json:"completed"`
		} `json:"status"`
		Outputs map[string]any `json:"outputs"`
	}
	if unmarshalErr := json.Unmarshal(body, &raw); unmarshalErr != nil {
		return false, nil //nolint:nilerr // malformed transient body retries on next tick
	}
	entry, ok := raw[promptID]
	if !ok {
		return false, nil
	}
	if strings.EqualFold(entry.Status.StatusStr, "error") {
		return false, errors.New("ComfyUI 远端执行失败，请检查模型或参数配置")
	}
	if entry.Status.Completed || len(entry.Outputs) > 0 {
		return true, nil
	}
	return false, nil
}

func (p *comfyUIProvider) downloadPromptOutputs(ctx context.Context, baseURL string, apiKey string, promptID string) ([]comfyOutputImage, error) {
	body, status, err := p.doJSONGet(ctx, baseURL+"/history/"+url.PathEscape(promptID), apiKey)
	if err != nil {
		return nil, fmt.Errorf("查询 ComfyUI 历史输出失败：%w", err)
	}
	if status < 200 || status >= 300 {
		return nil, fmt.Errorf("查询 ComfyUI 历史输出失败（HTTP %d）", status)
	}
	refs := extractComfyOutputRefs(body, promptID)
	results := make([]comfyOutputImage, 0, len(refs))
	for _, ref := range refs {
		img, err := p.downloadOneViewImage(ctx, baseURL, apiKey, ref)
		if err != nil {
			return nil, err
		}
		results = append(results, img)
	}
	return results, nil
}

type comfyViewRef struct {
	Filename  string `json:"filename"`
	Subfolder string `json:"subfolder"`
	Type      string `json:"type"`
}

func extractComfyOutputRefs(historyBody []byte, promptID string) []comfyViewRef {
	var raw map[string]struct {
		Outputs map[string]struct {
			Images []comfyViewRef `json:"images"`
		} `json:"outputs"`
	}
	if json.Unmarshal(historyBody, &raw) != nil {
		return nil
	}
	entry, ok := raw[promptID]
	if !ok {
		return nil
	}
	preferred := make([]comfyViewRef, 0)
	fallback := make([]comfyViewRef, 0)
	for _, nodeOut := range entry.Outputs {
		for _, img := range nodeOut.Images {
			if strings.TrimSpace(img.Filename) == "" {
				continue
			}
			if img.Type == "" || img.Type == "output" {
				preferred = append(preferred, img)
			} else {
				fallback = append(fallback, img)
			}
		}
	}
	if len(preferred) > 0 {
		return preferred
	}
	return fallback
}

func (p *comfyUIProvider) downloadOneViewImage(ctx context.Context, baseURL string, apiKey string, ref comfyViewRef) (comfyOutputImage, error) {
	q := url.Values{}
	q.Set("filename", ref.Filename)
	if ref.Subfolder != "" {
		q.Set("subfolder", ref.Subfolder)
	}
	imgType := ref.Type
	if imgType == "" {
		imgType = "output"
	}
	q.Set("type", imgType)

	httpReq, err := http.NewRequestWithContext(ctx, http.MethodGet, baseURL+"/view?"+q.Encode(), nil)
	if err != nil {
		return comfyOutputImage{}, err
	}
	applyComfyAuthHeaders(httpReq.Header, apiKey)

	resp, err := p.httpClient.Do(httpReq)
	if err != nil {
		return comfyOutputImage{}, fmt.Errorf("下载生成图片失败：%w", err)
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return comfyOutputImage{}, fmt.Errorf("下载生成图片失败（HTTP %d）", resp.StatusCode)
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, 64<<20))
	if err != nil {
		return comfyOutputImage{}, err
	}
	mimeType := strings.Split(resp.Header.Get("Content-Type"), ";")[0]
	if !strings.HasPrefix(mimeType, "image/") {
		mimeType = mimeFromExt(filepath.Ext(ref.Filename))
	}
	return comfyOutputImage{
		Subfolder: ref.Subfolder,
		Filename:  ref.Filename,
		Mime:      mimeType,
		Data:      data,
		DataURL:   fmt.Sprintf("data:%s;base64,%s", mimeType, base64.StdEncoding.EncodeToString(data)),
	}, nil
}

func (p *comfyUIProvider) bestEffortInterrupt(baseURL string, apiKey string, promptID string) {
	ctx, cancel := context.WithTimeout(context.Background(), comfyInterruptTimeout)
	defer cancel()

	intReq, err := http.NewRequestWithContext(ctx, http.MethodPost, baseURL+"/interrupt", bytes.NewReader([]byte(`{}`)))
	if err == nil {
		intReq.Header.Set("Content-Type", "application/json")
		applyComfyAuthHeaders(intReq.Header, apiKey)
		if resp, doErr := p.httpClient.Do(intReq); doErr == nil {
			_ = resp.Body.Close()
		}
	}
	if promptID != "" {
		body, _ := json.Marshal(map[string]any{"delete": []string{promptID}})
		qReq, err := http.NewRequestWithContext(ctx, http.MethodPost, baseURL+"/queue", bytes.NewReader(body))
		if err == nil {
			qReq.Header.Set("Content-Type", "application/json")
			applyComfyAuthHeaders(qReq.Header, apiKey)
			if resp, doErr := p.httpClient.Do(qReq); doErr == nil {
				_ = resp.Body.Close()
			}
		}
	}
}

func (p *comfyUIProvider) doJSONGet(ctx context.Context, targetURL string, apiKey string) ([]byte, int, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, targetURL, nil)
	if err != nil {
		return nil, 0, err
	}
	applyComfyAuthHeaders(req.Header, apiKey)
	resp, err := p.httpClient.Do(req)
	if err != nil {
		return nil, 0, err
	}
	defer func() { _ = resp.Body.Close() }()
	body, err := io.ReadAll(io.LimitReader(resp.Body, 32<<20))
	return body, resp.StatusCode, err
}

func buildComfyWSURL(baseURL string, clientID string) (string, error) {
	parsed, err := url.Parse(baseURL)
	if err != nil {
		return "", err
	}
	if parsed.Scheme == "https" {
		parsed.Scheme = "wss"
	} else {
		parsed.Scheme = "ws"
	}
	parsed.Path = strings.TrimRight(parsed.Path, "/") + "/ws"
	q := parsed.Query()
	q.Set("clientId", clientID)
	parsed.RawQuery = q.Encode()
	return parsed.String(), nil
}

func deepCloneMap(src map[string]any) (map[string]any, error) {
	raw, err := json.Marshal(src)
	if err != nil {
		return nil, err
	}
	var out map[string]any
	if err := json.Unmarshal(raw, &out); err != nil {
		return nil, err
	}
	return out, nil
}

func injectComfyInputValue(prompt map[string]any, nodeID string, inputName string, value any) {
	nodeObj, ok := prompt[strings.TrimSpace(nodeID)].(map[string]any)
	if !ok {
		return
	}
	inputs, ok := nodeObj["inputs"].(map[string]any)
	if !ok {
		inputs = map[string]any{}
		nodeObj["inputs"] = inputs
	}
	inputs[strings.TrimSpace(inputName)] = value
}

func extractComfyPromptError(body []byte, status int) string {
	var payload struct {
		Error struct {
			Message string `json:"message"`
			Details string `json:"details"`
		} `json:"error"`
		NodeErrors map[string]struct {
			ClassType string `json:"class_type"`
			Errors    []struct {
				Message string `json:"message"`
				Details string `json:"details"`
			} `json:"errors"`
		} `json:"node_errors"`
	}
	if json.Unmarshal(body, &payload) == nil {
		for nodeID, ne := range payload.NodeErrors {
			if len(ne.Errors) > 0 {
				e := ne.Errors[0]
				return fmt.Sprintf("工作流节点 #%s (%s) 参数校验失败：%s %s", nodeID, ne.ClassType, e.Message, e.Details)
			}
		}
		if payload.Error.Message != "" {
			return fmt.Sprintf("ComfyUI 拒绝执行：%s %s", payload.Error.Message, payload.Error.Details)
		}
	}
	return fmt.Sprintf("ComfyUI 提交工作流失败（HTTP %d）", status)
}

func emitComfyProgress(fn comfyProgressFunc, message string, progress *float64) {
	if fn != nil {
		fn(message, progress)
	}
}

func float64Ptr(v float64) *float64 {
	cp := v
	return &cp
}
