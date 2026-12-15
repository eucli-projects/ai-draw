package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

const testExternalKey = "aidk_test_aaaaaaaaaaaaaaaaaaaaaaaa"

func freeLocalPort(t *testing.T) int {
	t.Helper()
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("allocate free port: %v", err)
	}
	port := l.Addr().(*net.TCPAddr).Port
	_ = l.Close()
	return port
}

func startExternalTestService(t *testing.T) (*service, *recordingSink, string, string) {
	t.Helper()
	sink := &recordingSink{}
	svc, err := newService(t.TempDir(), sink)
	if err != nil {
		t.Fatalf("newService failed: %v", err)
	}
	t.Cleanup(func() { svc.dispose() })

	port := freeLocalPort(t)
	res, err := svc.dispatch("externalControl.save", mustJSON(t, map[string]any{
		"enabled": true,
		"port":    port,
		"apiKey":  testExternalKey,
	}))
	if err != nil {
		t.Fatalf("externalControl.save failed: %v", err)
	}
	status := toMap(t, res)
	if status["running"] != true {
		t.Fatalf("expected external server running, got %+v", status)
	}
	addr := asString(status["address"])
	if !strings.HasPrefix(addr, "127.0.0.1:") {
		t.Fatalf("expected loopback bind 127.0.0.1, got %q", addr)
	}
	return svc, sink, "http://" + addr, testExternalKey
}

func toMap(t *testing.T, v any) map[string]any {
	t.Helper()
	raw, err := json.Marshal(v)
	if err != nil {
		t.Fatalf("marshal value: %v", err)
	}
	var out map[string]any
	if err := json.Unmarshal(raw, &out); err != nil {
		t.Fatalf("unmarshal map: %v", err)
	}
	return out
}

type extTestResp struct {
	StatusCode int
	Header     http.Header
}

func doExtReq(t *testing.T, method, url, key string, body any) (extTestResp, map[string]any) {
	t.Helper()
	var reader io.Reader
	if body != nil {
		raw, err := json.Marshal(body)
		if err != nil {
			t.Fatalf("marshal request body: %v", err)
		}
		reader = bytes.NewReader(raw)
	}
	req, err := http.NewRequest(method, url, reader)
	if err != nil {
		t.Fatalf("new request: %v", err)
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if key != "" {
		req.Header.Set("Authorization", "Bearer "+key)
	}
	resp, err := (&http.Client{Timeout: 10 * time.Second}).Do(req)
	if err != nil {
		t.Fatalf("do request %s %s: %v", method, url, err)
	}
	raw, err := io.ReadAll(resp.Body)
	_ = resp.Body.Close()
	if err != nil {
		t.Fatalf("read response body: %v", err)
	}
	var parsed map[string]any
	if len(bytes.TrimSpace(raw)) > 0 {
		if err := json.Unmarshal(raw, &parsed); err != nil {
			t.Fatalf("invalid json response (%d): %s", resp.StatusCode, string(raw))
		}
	}
	return extTestResp{StatusCode: resp.StatusCode, Header: resp.Header}, parsed
}

func sinkHasScope(sink *recordingSink, scope string) bool {
	sink.mu.Lock()
	defer sink.mu.Unlock()
	for _, ev := range sink.events {
		if ev.Name != eventStorageChanged {
			continue
		}
		m, ok := ev.Payload.(map[string]any)
		if ok && asString(m["scope"]) == scope {
			return true
		}
	}
	return false
}

func TestExternalControlLifecycleSecurityAndPersistence(t *testing.T) {
	dataDir := t.TempDir()
	svc, err := newService(dataDir, &recordingSink{})
	if err != nil {
		t.Fatalf("newService failed: %v", err)
	}

	// Default disabled.
	stRes, err := svc.dispatch("externalControl.status", nil)
	if err != nil {
		t.Fatalf("status failed: %v", err)
	}
	st := toMap(t, stRes)
	if st["enabled"] != false || st["running"] != false || intNumber(st["port"]) != defaultExternalControlPort {
		t.Fatalf("unexpected default status: %+v", st)
	}

	// Generate key does not persist until save.
	genRes, err := svc.dispatch("externalControl.generateKey", nil)
	if err != nil {
		t.Fatalf("generateKey failed: %v", err)
	}
	genKey := asString(toMap(t, genRes)["apiKey"])
	if !strings.HasPrefix(genKey, "aidk_") || len(genKey) < 20 {
		t.Fatalf("unexpected generated key: %q", genKey)
	}
	stAfterGen := toMap(t, mustDispatch(t, svc, "externalControl.status", nil))
	if asString(stAfterGen["apiKey"]) != "" {
		t.Fatalf("generateKey must not persist before save")
	}

	// Reject bad port and bad key when enabled.
	if _, err := svc.dispatch("externalControl.save", mustJSON(t, map[string]any{"enabled": true, "port": 0, "apiKey": genKey})); err == nil {
		t.Fatalf("expected error on port=0")
	}
	if _, err := svc.dispatch("externalControl.save", mustJSON(t, map[string]any{"enabled": true, "port": 70000, "apiKey": genKey})); err == nil {
		t.Fatalf("expected error on port=70000")
	}
	if _, err := svc.dispatch("externalControl.save", mustJSON(t, map[string]any{"enabled": true, "port": freeLocalPort(t), "apiKey": "short"})); err == nil {
		t.Fatalf("expected error on short key")
	}
	if _, err := svc.dispatch("externalControl.save", mustJSON(t, map[string]any{"enabled": true, "port": freeLocalPort(t), "apiKey": "aidk_has space inside 123456"})); err == nil {
		t.Fatalf("expected error on whitespace key")
	}

	// Enable on free port.
	port1 := freeLocalPort(t)
	stEnabled := toMap(t, mustDispatch(t, svc, "externalControl.save", map[string]any{
		"enabled": true,
		"port":    port1,
		"apiKey":  genKey,
	}))
	if stEnabled["running"] != true || intNumber(stEnabled["port"]) != port1 {
		t.Fatalf("expected running on %d, got %+v", port1, stEnabled)
	}
	baseURL := fmt.Sprintf("http://127.0.0.1:%d", port1)

	// Missing / wrong key -> 401 + Cache-Control: no-store.
	resp, _ := doExtReq(t, "GET", baseURL+"/api/v1/health", "", nil)
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("expected 401 without key, got %d", resp.StatusCode)
	}
	if resp.Header.Get("Cache-Control") != "no-store" {
		t.Fatalf("expected Cache-Control: no-store, got %q", resp.Header.Get("Cache-Control"))
	}
	resp, _ = doExtReq(t, "GET", baseURL+"/api/v1/health", "aidk_wrong_key_000000000000", nil)
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("expected 401 on wrong key, got %d", resp.StatusCode)
	}

	// Accept X-API-Key header as well as Bearer.
	req, _ := http.NewRequest("GET", baseURL+"/api/v1/health", nil)
	req.Header.Set("X-API-Key", genKey)
	xResp, err := (&http.Client{Timeout: 5 * time.Second}).Do(req)
	if err != nil {
		t.Fatalf("X-API-Key request failed: %v", err)
	}
	_ = xResp.Body.Close()
	if xResp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 with X-API-Key, got %d", xResp.StatusCode)
	}

	// Hot-rotate key on same port.
	newKey := "aidk_rotated_bbbbbbbbbbbbbbbbbbbb"
	mustDispatch(t, svc, "externalControl.save", map[string]any{
		"enabled": true,
		"port":    port1,
		"apiKey":  newKey,
	})
	resp, _ = doExtReq(t, "GET", baseURL+"/api/v1/health", genKey, nil)
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("old key should be rejected immediately after rotation, got %d", resp.StatusCode)
	}
	resp, _ = doExtReq(t, "GET", baseURL+"/api/v1/health", newKey, nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("new key should succeed, got %d", resp.StatusCode)
	}

	// Switch to new port.
	port2 := freeLocalPort(t)
	mustDispatch(t, svc, "externalControl.save", map[string]any{
		"enabled": true,
		"port":    port2,
		"apiKey":  newKey,
	})
	resp, _ = doExtReq(t, "GET", fmt.Sprintf("http://127.0.0.1:%d/api/v1/health", port2), newKey, nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 on new port %d, got %d", port2, resp.StatusCode)
	}

	// Restart service on same dataDir -> automatically listens again!
	svc.dispose()
	svc2, err := newService(dataDir, &recordingSink{})
	if err != nil {
		t.Fatalf("restart newService failed: %v", err)
	}
	defer svc2.dispose()
	resp, _ = doExtReq(t, "GET", fmt.Sprintf("http://127.0.0.1:%d/api/v1/health", port2), newKey, nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("expected persisted external server after restart, got %d", resp.StatusCode)
	}

	// Disable stops listener.
	stOff := toMap(t, mustDispatch(t, svc2, "externalControl.save", map[string]any{
		"enabled": false,
		"port":    port2,
		"apiKey":  newKey,
	}))
	if stOff["running"] != false || stOff["enabled"] != false {
		t.Fatalf("expected disabled status, got %+v", stOff)
	}
}

func mustDispatch(t *testing.T, svc *service, method string, params any) any {
	t.Helper()
	var raw json.RawMessage
	if params != nil {
		raw = mustJSON(t, params)
	}
	res, err := svc.dispatch(method, raw)
	if err != nil {
		t.Fatalf("dispatch %s failed: %v", method, err)
	}
	return res
}

func TestExternalSettingsProvidersAndOptimisticLock(t *testing.T) {
	_, sink, baseURL, key := startExternalTestService(t)

	// Health
	resp, body := doExtReq(t, "GET", baseURL+"/api/v1/health", key, nil)
	if resp.StatusCode != http.StatusOK || body["ok"] != true {
		t.Fatalf("health failed: %d %+v", resp.StatusCode, body)
	}

	// Settings read & patch with optimistic locking
	resp, sBody := doExtReq(t, "GET", baseURL+"/api/v1/settings", key, nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("get settings failed: %d %+v", resp.StatusCode, sBody)
	}
	ver := asString(sBody["version"])
	if len(ver) != 64 {
		t.Fatalf("expected 64-char sha256 version, got %q", ver)
	}

	// Stale version rejected with 409 VERSION_CONFLICT.
	resp, conflict := doExtReq(t, "PATCH", baseURL+"/api/v1/settings", key, map[string]any{
		"debugMode":       true,
		"expectedVersion": "deadbeef0000",
	})
	if resp.StatusCode != http.StatusConflict {
		t.Fatalf("expected 409 on stale version, got %d %+v", resp.StatusCode, conflict)
	}
	if asString(conflict["currentVersion"]) != ver {
		t.Fatalf("expected currentVersion=%s in 409 payload, got %+v", ver, conflict)
	}

	// 8-char prefix version accepted.
	resp, patched := doExtReq(t, "PATCH", baseURL+"/api/v1/settings", key, map[string]any{
		"debugMode":          true,
		"requestTimeoutSec":  180,
		"promptHistoryLimit": 30,
		"expectedVersion":    ver[:8],
	})
	if resp.StatusCode != http.StatusOK || patched["ok"] != true {
		t.Fatalf("patch settings with 8-char prefix failed: %d %+v", resp.StatusCode, patched)
	}
	if !sinkHasScope(sink, "settings") {
		t.Fatalf("expected storage.changed scope=settings")
	}

	// Add image provider with secret key -> masked by default, revealed on revealSecrets=true.
	resp, pAdd := doExtReq(t, "POST", baseURL+"/api/v1/providers", key, map[string]any{
		"name":      "OpenAI 测试源",
		"baseUrl":   "https://example.invalid/v1",
		"apiKey":    "sk-test-secret-value-9999",
		"protocol":  "images",
		"models":    []string{"gpt-image-1", "dall-e-3"},
		"model":     "gpt-image-1",
		"setActive": true,
	})
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("add provider failed: %d %+v", resp.StatusCode, pAdd)
	}
	provID := asString(toMap(t, pAdd["data"])["id"])

	// List masked
	resp, pList := doExtReq(t, "GET", baseURL+"/api/v1/providers", key, nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("list providers failed: %d", resp.StatusCode)
	}
	rawList, _ := json.Marshal(pList)
	if strings.Contains(string(rawList), "sk-test-secret-value-9999") {
		t.Fatalf("provider apiKey must be masked by default: %s", string(rawList))
	}

	// Get by name & revealSecrets
	resp, pGet := doExtReq(t, "GET", baseURL+"/api/v1/providers/OpenAI%20%E6%B5%8B%E8%AF%95%E6%BA%90?revealSecrets=true", key, nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("get provider by name failed: %d %+v", resp.StatusCode, pGet)
	}
	if asString(toMap(t, pGet["data"])["apiKey"]) != "sk-test-secret-value-9999" {
		t.Fatalf("expected revealed apiKey, got %+v", pGet)
	}

	// Duplicate & delete rules: cannot delete last provider; deleting active switches active.
	resp, pDup := doExtReq(t, "POST", baseURL+"/api/v1/providers/"+provID+"/duplicate", key, map[string]any{})
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("duplicate provider failed: %d %+v", resp.StatusCode, pDup)
	}
	dupID := asString(toMap(t, pDup["data"])["id"])

	// Delete without expectedVersion or force rejected.
	resp, _ = doExtReq(t, "DELETE", baseURL+"/api/v1/providers/"+dupID, key, map[string]any{})
	if resp.StatusCode != http.StatusBadRequest && resp.StatusCode != http.StatusConflict {
		t.Fatalf("expected rejection on blind delete without version/force, got %d", resp.StatusCode)
	}
	// Delete with force succeeds.
	resp, _ = doExtReq(t, "DELETE", baseURL+"/api/v1/providers/"+dupID, key, map[string]any{"force": true})
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("force delete provider failed: %d", resp.StatusCode)
	}
	// Delete the added provider (leaving only the default provider), then try deleting the last one -> must fail 400!
	resp, _ = doExtReq(t, "DELETE", baseURL+"/api/v1/providers/"+provID, key, map[string]any{"force": true})
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("delete active provider failed: %d", resp.StatusCode)
	}
	resp, rem := doExtReq(t, "GET", baseURL+"/api/v1/providers", key, nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("list remaining providers failed: %d", resp.StatusCode)
	}
	lastID := asString(toMap(t, rem["data"])["activeProviderId"])
	resp, _ = doExtReq(t, "DELETE", baseURL+"/api/v1/providers/"+lastID, key, map[string]any{"force": true})
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("expected 400 refusing to delete last provider, got %d", resp.StatusCode)
	}

	// Prompt history add / delete / clear.
	resp, _ = doExtReq(t, "POST", baseURL+"/api/v1/prompt-history", key, map[string]any{"text": "赛博朋克雨夜"})
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("add prompt history failed: %d", resp.StatusCode)
	}
	resp, ph := doExtReq(t, "GET", baseURL+"/api/v1/prompt-history", key, nil)
	if resp.StatusCode != http.StatusOK || len(normalizeStringList(toMap(t, ph["data"])["items"])) != 1 {
		t.Fatalf("unexpected prompt history: %+v", ph)
	}
	resp, _ = doExtReq(t, "DELETE", baseURL+"/api/v1/prompt-history", key, map[string]any{"clear": true, "force": true})
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("clear prompt history failed: %d", resp.StatusCode)
	}
}

func TestExternalComfyProvidersAndWorkflows(t *testing.T) {
	comfyStub := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/system_stats":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"system":  map[string]any{"comfyui_version": "0.3.10"},
				"devices": []map[string]any{{"name": "RTX Test", "vram_total": 16000000000, "vram_free": 12000000000}},
			})
		case "/queue":
			_ = json.NewEncoder(w).Encode(map[string]any{"queue_running": []any{}, "queue_pending": []any{}})
		case "/object_info":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"KSampler": map[string]any{"input": map[string]any{"required": map[string]any{"steps": []any{"INT", map[string]any{"min": 1, "max": 100}}}}},
			})
		default:
			http.NotFound(w, r)
		}
	}))
	defer comfyStub.Close()

	_, sink, baseURL, key := startExternalTestService(t)

	// Add ComfyUI provider & ping & object-info
	resp, cpAdd := doExtReq(t, "POST", baseURL+"/api/v1/comfy/providers", key, map[string]any{
		"name":      "本地 Comfy",
		"baseUrl":   comfyStub.URL,
		"setActive": true,
	})
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("add comfy provider failed: %d %+v", resp.StatusCode, cpAdd)
	}
	cpID := asString(toMap(t, cpAdd["data"])["id"])

	resp, pingRes := doExtReq(t, "POST", baseURL+"/api/v1/comfy/providers/active/ping", key, map[string]any{})
	if resp.StatusCode != http.StatusOK || toMap(t, pingRes["data"])["ok"] != true {
		t.Fatalf("comfy ping failed: %d %+v", resp.StatusCode, pingRes)
	}

	resp, objRes := doExtReq(t, "POST", baseURL+"/api/v1/comfy/providers/"+cpID+"/object-info", key, map[string]any{
		"nodeTypes": []string{"KSampler"},
	})
	if resp.StatusCode != http.StatusOK || intNumber(toMap(t, objRes["data"])["totalNodeTypes"]) != 1 {
		t.Fatalf("comfy object-info failed: %d %+v", resp.StatusCode, objRes)
	}

	// Reject ComfyUI canvas format JSON on workflow import!
	resp, canvasErr := doExtReq(t, "POST", baseURL+"/api/v1/workflows/import", key, map[string]any{
		"name":        "错误画布",
		"rawWorkflow": map[string]any{"nodes": []any{}, "links": []any{}},
	})
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("expected 400 on ComfyUI canvas workflow, got %d %+v", resp.StatusCode, canvasErr)
	}

	// Import valid API workflow
	rawWF := map[string]any{
		"3": map[string]any{
			"class_type": "KSampler",
			"inputs": map[string]any{
				"seed":  42,
				"steps": 20,
				"cfg":   7.5,
				"model": []any{"4", 0},
			},
			"_meta": map[string]any{"title": "主采样器"},
		},
		"6": map[string]any{
			"class_type": "CLIPTextEncode",
			"inputs":     map[string]any{"text": "a cute cat", "clip": []any{"4", 1}},
			"_meta":      map[string]any{"title": "正向提示词"},
		},
	}
	resp, wfAdd := doExtReq(t, "POST", baseURL+"/api/v1/workflows/import", key, map[string]any{
		"name":        "标准文生图",
		"rawWorkflow": rawWF,
		"setActive":   true,
	})
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("import workflow failed: %d %+v", resp.StatusCode, wfAdd)
	}
	wfID := asString(toMap(t, wfAdd["data"])["id"])
	if !sinkHasScope(sink, "comfyWorkflows") {
		t.Fatalf("expected storage.changed scope=comfyWorkflows")
	}

	// Patch workflow values & verify persisted
	resp, wfPatch := doExtReq(t, "PATCH", baseURL+"/api/v1/workflows/"+wfID, key, map[string]any{
		"name":   "标准文生图 v2",
		"values": map[string]any{"3.steps": 28, "6.text": "a golden retriever"},
		"force":  true,
	})
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("patch workflow failed: %d %+v", resp.StatusCode, wfPatch)
	}
	resp, wfGet := doExtReq(t, "GET", baseURL+"/api/v1/workflows/"+wfID, key, nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("get workflow failed: %d", resp.StatusCode)
	}
	vals := toMap(t, toMap(t, wfGet["data"])["values"])
	if intNumber(vals["3.steps"]) != 28 || asString(vals["6.text"]) != "a golden retriever" {
		t.Fatalf("unexpected patched workflow values: %+v", vals)
	}

	// Delete workflow
	resp, _ = doExtReq(t, "DELETE", baseURL+"/api/v1/workflows/"+wfID, key, map[string]any{"force": true})
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("delete workflow failed: %d", resp.StatusCode)
	}
}

func TestExternalPromptRefAndOutputLibraries(t *testing.T) {
	_, sink, baseURL, key := startExternalTestService(t)

	// --- Prompt Library ---
	resp, pfAdd := doExtReq(t, "POST", baseURL+"/api/v1/prompt-library/folders", key, map[string]any{
		"name":      "人物风格",
		"setActive": true,
	})
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("create prompt folder failed: %d %+v", resp.StatusCode, pfAdd)
	}
	pfID := asString(toMap(t, pfAdd["data"])["id"])

	resp, pAdd := doExtReq(t, "POST", baseURL+"/api/v1/prompt-library/prompts", key, map[string]any{
		"folderId": pfID,
		"text":     "日系水彩少女，柔和光线",
	})
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("add prompt failed: %d %+v", resp.StatusCode, pAdd)
	}
	promptID := asString(toMap(t, pAdd["data"])["id"])

	resp, pSearch := doExtReq(t, "GET", baseURL+"/api/v1/prompt-library/search?q=%E6%B0%B4%E5%BD%A9", key, nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("search prompt failed: %d %+v", resp.StatusCode, pSearch)
	}
	matches, _ := toMap(t, pSearch["data"])["items"].([]any)
	if len(matches) != 1 {
		t.Fatalf("expected 1 prompt search match, got %+v", pSearch)
	}

	// Update prompt & delete prompt
	resp, _ = doExtReq(t, "PATCH", baseURL+"/api/v1/prompt-library/prompts/"+promptID, key, map[string]any{
		"text":  "日系水彩少女，樱花背景",
		"force": true,
	})
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("update prompt failed: %d", resp.StatusCode)
	}
	resp, _ = doExtReq(t, "DELETE", baseURL+"/api/v1/prompt-library/prompts/"+promptID, key, map[string]any{"force": true})
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("delete prompt failed: %d", resp.StatusCode)
	}

	// Deleting last remaining prompt folder must be refused.
	resp, _ = doExtReq(t, "DELETE", baseURL+"/api/v1/prompt-library/folders/"+pfID, key, map[string]any{"force": true})
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("delete second prompt folder failed: %d", resp.StatusCode)
	}
	resp, pl := doExtReq(t, "GET", baseURL+"/api/v1/prompt-library", key, nil)
	lastFolderID := asString(toMap(t, pl["data"])["activeFolderId"])
	resp, _ = doExtReq(t, "DELETE", baseURL+"/api/v1/prompt-library/folders/"+lastFolderID, key, map[string]any{"force": true})
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("expected 400 refusing to delete last prompt folder, got %d", resp.StatusCode)
	}
	if !sinkHasScope(sink, "promptLibrary") {
		t.Fatalf("expected storage.changed scope=promptLibrary")
	}

	// --- Reference Library (folders, cycle protection, import, assign/favorite, reorder, export, delete) ---
	resp, rf1 := doExtReq(t, "POST", baseURL+"/api/v1/ref-library/folders", key, map[string]any{"name": "角色参考"})
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("create ref folder 1 failed: %d %+v", resp.StatusCode, rf1)
	}
	rf1ID := asString(toMap(t, rf1["data"])["id"])

	resp, rf2 := doExtReq(t, "POST", baseURL+"/api/v1/ref-library/folders", key, map[string]any{"name": "服饰细节", "parentId": rf1ID})
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("create ref folder 2 failed: %d %+v", resp.StatusCode, rf2)
	}
	rf2ID := asString(toMap(t, rf2["data"])["id"])

	// Cycle protection: setting rf1 parent to its child rf2 must fail 400!
	resp, _ = doExtReq(t, "PATCH", baseURL+"/api/v1/ref-library/folders/"+rf1ID, key, map[string]any{
		"parentId": rf2ID,
		"force":    true,
	})
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("expected 400 on folder parent cycle, got %d", resp.StatusCode)
	}

	// Import two reference images, assigning first directly into rf1.
	resp, imp1 := doExtReq(t, "POST", baseURL+"/api/v1/ref-library/import", key, map[string]any{
		"dataUrlOrBase64": testPNGDataURL,
		"folderIds":       []string{rf1ID},
	})
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("import ref 1 failed: %d %+v", resp.StatusCode, imp1)
	}
	refPath1 := asString(toMap(t, imp1["data"])["savedPath"])

	resp, imp2 := doExtReq(t, "POST", baseURL+"/api/v1/ref-library/import", key, map[string]any{
		"dataUrlOrBase64": testPNGDataURL,
	})
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("import ref 2 failed: %d %+v", resp.StatusCode, imp2)
	}
	refPath2 := asString(toMap(t, imp2["data"])["savedPath"])

	// Assign refPath2 to rf1 (favorite) & reorder.
	resp, _ = doExtReq(t, "POST", baseURL+"/api/v1/ref-library/folders/"+rf1ID+"/assign", key, map[string]any{
		"paths": []string{refPath2},
		"mode":  "add",
	})
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("assign ref2 failed: %d", resp.StatusCode)
	}
	resp, _ = doExtReq(t, "POST", baseURL+"/api/v1/ref-library/folders/"+rf1ID+"/reorder", key, map[string]any{
		"paths": []string{refPath2, refPath1},
	})
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("reorder ref folder failed: %d", resp.StatusCode)
	}

	// Filter by folder
	resp, refList := doExtReq(t, "GET", baseURL+"/api/v1/ref-library?folder="+rf1ID, key, nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("list ref library failed: %d %+v", resp.StatusCode, refList)
	}
	refItems, _ := toMap(t, refList["data"])["items"].([]any)
	if len(refItems) != 2 || asString(toMap(t, refItems[0])["path"]) != refPath2 {
		t.Fatalf("expected reordered 2 items starting with %s, got %+v", refPath2, refItems)
	}

	// Path traversal blocked
	resp, _ = doExtReq(t, "GET", baseURL+"/api/v1/ref-library/images/content?path=../settings.json", key, nil)
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("expected 400 on path traversal, got %d", resp.StatusCode)
	}

	// Export ref image
	exportDir := t.TempDir()
	resp, expRes := doExtReq(t, "POST", baseURL+"/api/v1/ref-library/images/export", key, map[string]any{
		"paths":     []string{refPath1},
		"targetDir": exportDir,
	})
	if resp.StatusCode != http.StatusOK || len(normalizeStringList(toMap(t, expRes["data"])["exportedPaths"])) != 1 {
		t.Fatalf("export ref failed: %d %+v", resp.StatusCode, expRes)
	}

	// Delete refPath1 cleans index!
	resp, _ = doExtReq(t, "DELETE", baseURL+"/api/v1/ref-library/images", key, map[string]any{
		"paths": []string{refPath1},
		"force": true,
	})
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("delete ref image failed: %d", resp.StatusCode)
	}
	resp, refAfterDel := doExtReq(t, "GET", baseURL+"/api/v1/ref-library?folder="+rf1ID, key, nil)
	refItemsAfter, _ := toMap(t, refAfterDel["data"])["items"].([]any)
	if len(refItemsAfter) != 1 {
		t.Fatalf("expected deleted image removed from folder index, got %+v", refItemsAfter)
	}
	if !sinkHasScope(sink, "refLibrary") {
		t.Fatalf("expected storage.changed scope=refLibrary")
	}

	// --- Output Gallery (dir, import, to-ref favorite, export, delete) ---
	customOutDir := filepath.Join(t.TempDir(), "custom-out")
	resp, _ = doExtReq(t, "PUT", baseURL+"/api/v1/outputs/dir", key, map[string]any{"outputDir": "relative/path"})
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("expected 400 on relative outputDir, got %d", resp.StatusCode)
	}
	resp, dirSet := doExtReq(t, "PUT", baseURL+"/api/v1/outputs/dir", key, map[string]any{"outputDir": customOutDir})
	if resp.StatusCode != http.StatusOK || asString(toMap(t, dirSet["data"])["outputDir"]) != customOutDir {
		t.Fatalf("set output dir failed: %d %+v", resp.StatusCode, dirSet)
	}
	resp, outImp := doExtReq(t, "POST", baseURL+"/api/v1/outputs/import", key, map[string]any{"dataUrlOrBase64": testPNGDataURL})
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("import output image failed: %d %+v", resp.StatusCode, outImp)
	}
	outPath := asString(toMap(t, outImp["data"])["savedPath"])

	// Promote output image to ref library folder rf2 (one-click favorite!)
	resp, toRef := doExtReq(t, "POST", baseURL+"/api/v1/outputs/to-ref", key, map[string]any{
		"paths":     []string{outPath},
		"folderIds": []string{rf2ID},
	})
	if resp.StatusCode != http.StatusOK || len(normalizeStringList(toMap(t, toRef["data"])["savedPaths"])) != 1 {
		t.Fatalf("output to-ref failed: %d %+v", resp.StatusCode, toRef)
	}
	if !sinkHasScope(sink, "outputImages") {
		t.Fatalf("expected storage.changed scope=outputImages")
	}
}

func TestExternalGenerateWaitCancelAndConcurrency(t *testing.T) {
	// Stub OpenAI-compatible server supporting images/generations, images/edits, and slow cancelable request.
	slowStarted := make(chan struct{}, 1)
	releaseSlow := make(chan struct{})
	openaiStub := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.Contains(r.Header.Get("Authorization"), "slow-key") {
			select {
			case slowStarted <- struct{}{}:
			default:
			}
			select {
			case <-r.Context().Done():
			case <-releaseSlow:
			}
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"data": []map[string]any{{"b64_json": testPNGBase64}},
		})
	}))
	defer func() {
		close(releaseSlow)
		openaiStub.CloseClientConnections()
		openaiStub.Close()
	}()

	// Stub ComfyUI server supporting /prompt, /history/{id}, /view.
	comfyStub := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == "POST" && r.URL.Path == "/prompt":
			_ = json.NewEncoder(w).Encode(map[string]any{"prompt_id": "comfy-job-1"})
		case r.Method == "GET" && r.URL.Path == "/history/comfy-job-1":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"comfy-job-1": map[string]any{
					"status": map[string]any{"completed": true, "status_str": "success"},
					"outputs": map[string]any{
						"9": map[string]any{
							"images": []map[string]any{{"filename": "res.png", "subfolder": "sub", "type": "output"}},
						},
					},
				},
			})
		case r.Method == "GET" && r.URL.Path == "/view":
			w.Header().Set("Content-Type", "image/png")
			raw, _ := os.ReadFile(writeTempPNG(t))
			_, _ = w.Write(raw)
		default:
			http.NotFound(w, r)
		}
	}))
	defer comfyStub.Close()

	_, _, baseURL, key := startExternalTestService(t)

	// Setup normal provider + slow provider + comfy provider + comfy workflow + ref image.
	_, pRes := doExtReq(t, "POST", baseURL+"/api/v1/providers", key, map[string]any{
		"name":      "快速生图源",
		"baseUrl":   openaiStub.URL,
		"apiKey":    "fast-key-123456",
		"protocol":  "images",
		"models":    []string{"gpt-image-1"},
		"model":     "gpt-image-1",
		"setActive": true,
	})
	_ = pRes

	_, slowRes := doExtReq(t, "POST", baseURL+"/api/v1/providers", key, map[string]any{
		"name":     "慢速生图源",
		"baseUrl":  openaiStub.URL,
		"apiKey":   "slow-key-bbbbbb",
		"protocol": "images",
		"models":   []string{"gpt-image-1"},
		"model":    "gpt-image-1",
	})
	slowProvID := asString(toMap(t, slowRes["data"])["id"])

	_, _ = doExtReq(t, "POST", baseURL+"/api/v1/comfy/providers", key, map[string]any{
		"name":      "测试Comfy",
		"baseUrl":   comfyStub.URL,
		"setActive": true,
	})
	_, wfRes := doExtReq(t, "POST", baseURL+"/api/v1/workflows/import", key, map[string]any{
		"name": "测试流",
		"rawWorkflow": map[string]any{
			"3": map[string]any{"class_type": "KSampler", "inputs": map[string]any{"seed": 123, "steps": 10}},
			"6": map[string]any{"class_type": "CLIPTextEncode", "inputs": map[string]any{"text": "default"}},
		},
		"setActive": true,
	})
	wfID := asString(toMap(t, wfRes["data"])["id"])

	_, refImp := doExtReq(t, "POST", baseURL+"/api/v1/ref-library/import", key, map[string]any{"dataUrlOrBase64": testPNGDataURL})
	refPath := asString(toMap(t, refImp["data"])["savedPath"])

	// 1. Normal generation with refImagePaths + channel wait
	resp, genNormal := doExtReq(t, "POST", baseURL+"/api/v1/generate/normal", key, map[string]any{
		"prompt":        "雪山日出",
		"refImagePaths": []string{refPath},
		"batchCount":    1,
		"autoSave":      true,
	})
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("generate normal failed: %d %+v", resp.StatusCode, genNormal)
	}
	tasks, _ := toMap(t, genNormal["data"])["tasks"].([]any)
	if len(tasks) != 1 {
		t.Fatalf("expected 1 task, got %+v", genNormal)
	}
	taskID := asString(toMap(t, tasks[0])["id"])

	resp, waited := doExtReq(t, "GET", baseURL+"/api/v1/tasks/"+taskID+"/wait?timeoutSec=10", key, nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("wait task failed: %d %+v", resp.StatusCode, waited)
	}
	doneTask := toMap(t, toMap(t, waited["data"])["task"])
	if asString(doneTask["status"]) != generationStatusSucceeded || asString(doneTask["savedPath"]) == "" {
		t.Fatalf("expected succeeded task with savedPath, got %+v", doneTask)
	}

	// Verify task history recorded!
	resp, hist := doExtReq(t, "GET", baseURL+"/api/v1/task-history", key, nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("get task history failed: %d %+v", resp.StatusCode, hist)
	}
	histItems, _ := toMap(t, hist["data"])["items"].([]any)
	if len(histItems) == 0 {
		t.Fatalf("expected generated task recorded in task history")
	}

	// 2. Local edit generation
	resp, genEdit := doExtReq(t, "POST", baseURL+"/api/v1/generate/local-edit", key, map[string]any{
		"prompt": "把帽子变成红色",
		"cropImage": map[string]any{
			"name":    "crop.png",
			"dataUrl": testPNGDataURL,
			"width":   1,
			"height":  1,
		},
		"autoSave": true,
	})
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("generate local-edit failed: %d %+v", resp.StatusCode, genEdit)
	}
	editTaskID := asString(toMap(t, toMap(t, genEdit["data"])["task"])["id"])
	resp, editWaited := doExtReq(t, "GET", baseURL+"/api/v1/tasks/"+editTaskID+"/wait?timeoutSec=10", key, nil)
	if resp.StatusCode != http.StatusOK || asString(toMap(t, toMap(t, editWaited["data"])["task"])["status"]) != generationStatusSucceeded {
		t.Fatalf("local-edit task did not succeed: %d %+v", resp.StatusCode, editWaited)
	}

	// 3. ComfyUI generation with param overrides & negative seed randomization (without mutating template!)
	resp, genComfy := doExtReq(t, "POST", baseURL+"/api/v1/generate/comfy", key, map[string]any{
		"workflowId":        wfID,
		"paramOverrides":    map[string]any{"3.seed": -1, "6.text": "forest cabin"},
		"autoSave":          true,
		"preserveSubfolder": true,
	})
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("generate comfy failed: %d %+v", resp.StatusCode, genComfy)
	}
	comfyTaskID := asString(toMap(t, toMap(t, genComfy["data"])["task"])["id"])
	resp, comfyWaited := doExtReq(t, "GET", baseURL+"/api/v1/tasks/"+comfyTaskID+"/wait?timeoutSec=10", key, nil)
	if resp.StatusCode != http.StatusOK || asString(toMap(t, toMap(t, comfyWaited["data"])["task"])["status"]) != generationStatusSucceeded {
		t.Fatalf("comfy task did not succeed: %d %+v", resp.StatusCode, comfyWaited)
	}
	// Verify workflow template original values stayed untouched
	_, wfCheck := doExtReq(t, "GET", baseURL+"/api/v1/workflows/"+wfID, key, nil)
	if asString(toMap(t, toMap(t, wfCheck["data"])["values"])["6.text"]) != "default" {
		t.Fatalf("generate comfy must not mutate saved workflow template values: %+v", wfCheck)
	}

	// 4. Cancel in-flight slow task & verify channel wait wakes immediately with canceled!
	resp, genSlow := doExtReq(t, "POST", baseURL+"/api/v1/generate/normal", key, map[string]any{
		"prompt":     "slow task",
		"providerId": slowProvID,
		"autoSave":   true,
	})
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("generate slow failed: %d %+v", resp.StatusCode, genSlow)
	}
	slowTasks, _ := toMap(t, genSlow["data"])["tasks"].([]any)
	slowTaskID := asString(toMap(t, slowTasks[0])["id"])
	select {
	case <-slowStarted:
	case <-time.After(3 * time.Second):
		t.Fatalf("timed out waiting for slow task to start")
	}
	resp, _ = doExtReq(t, "POST", baseURL+"/api/v1/tasks/"+slowTaskID+"/cancel", key, map[string]any{})
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("cancel slow task failed: %d", resp.StatusCode)
	}
	resp, slowWaited := doExtReq(t, "GET", baseURL+"/api/v1/tasks/"+slowTaskID+"/wait?timeoutSec=5", key, nil)
	if resp.StatusCode != http.StatusOK || asString(toMap(t, toMap(t, slowWaited["data"])["task"])["status"]) != generationStatusCanceled {
		t.Fatalf("expected canceled task, got %d %+v", resp.StatusCode, slowWaited)
	}

	// 5. Concurrent writes do not corrupt prompt library JSON.
	var wg sync.WaitGroup
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			doExtReq(t, "POST", baseURL+"/api/v1/prompt-library/prompts", key, map[string]any{
				"text": fmt.Sprintf("并发提示词-%d", idx),
			})
		}(i)
	}
	wg.Wait()
	resp, plFinal := doExtReq(t, "GET", baseURL+"/api/v1/prompt-library", key, nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("read prompt library after concurrent writes failed: %d", resp.StatusCode)
	}
	folders, _ := toMap(t, plFinal["data"])["folders"].([]any)
	prompts, _ := toMap(t, folders[0])["prompts"].([]any)
	if len(prompts) < 8 {
		t.Fatalf("expected all 8 concurrent prompts persisted, got %d", len(prompts))
	}
}

func writeTempPNG(t *testing.T) string {
	t.Helper()
	_, raw, err := normalizeImageInput(testPNGDataURL)
	if err != nil {
		t.Fatalf("decode test png: %v", err)
	}
	p := filepath.Join(t.TempDir(), "sample.png")
	if err := os.WriteFile(p, raw, 0o644); err != nil {
		t.Fatalf("write temp png: %v", err)
	}
	return p
}
