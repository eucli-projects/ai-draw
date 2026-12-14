package main

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/gorilla/websocket"
)

func TestComfyUIProviderPingObjectInfoAndGenerationWithSubfolder(t *testing.T) {
	tinyPNG, err := base64.StdEncoding.DecodeString("iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR42mP8z8BQDwAEhQGAhKmMIQAAAABJRU5ErkJggg==")
	if err != nil {
		t.Fatalf("decode png: %v", err)
	}

	var mu sync.Mutex
	var gotAuth string
	var uploadedFileName string
	var submittedPrompt map[string]any
	upgrader := websocket.Upgrader{CheckOrigin: func(*http.Request) bool { return true }}

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		gotAuth = r.Header.Get("Authorization")
		mu.Unlock()

		switch r.URL.Path {
		case "/system_stats":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"system":  map[string]any{"comfyui_version": "0.3.20"},
				"devices": []map[string]any{{"name": "NVIDIA L4", "vram_total": 24000000000, "vram_free": 20000000000}},
			})
		case "/queue":
			_ = json.NewEncoder(w).Encode(map[string]any{"queue_running": []any{}, "queue_pending": []any{}})
		case "/object_info":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"KSampler":           map[string]any{"input": map[string]any{"required": map[string]any{"steps": []any{"INT", map[string]any{"default": 20}}}}},
				"CheckpointLoader":   map[string]any{"input": map[string]any{"required": map[string]any{"ckpt_name": []any{[]string{"sdxl.safetensors"}}}}},
				"UnusedExtraNodeXYZ": map[string]any{"input": map[string]any{}},
			})
		case "/upload/image":
			if err := r.ParseMultipartForm(4 << 20); err != nil {
				http.Error(w, err.Error(), http.StatusBadRequest)
				return
			}
			_, fh, err := r.FormFile("image")
			if err != nil {
				http.Error(w, err.Error(), http.StatusBadRequest)
				return
			}
			mu.Lock()
			uploadedFileName = fh.Filename
			mu.Unlock()
			_ = json.NewEncoder(w).Encode(map[string]any{"name": fh.Filename, "subfolder": ""})
		case "/ws":
			conn, err := upgrader.Upgrade(w, r, nil)
			if err != nil {
				return
			}
			defer conn.Close()
			_ = conn.WriteJSON(map[string]any{"type": "progress", "data": map[string]any{"value": 10, "max": 20, "node": "3"}})
			<-time.After(150 * time.Millisecond)
			_ = conn.WriteJSON(map[string]any{"type": "executing", "data": map[string]any{"node": nil, "prompt_id": "pid-001"}})
			<-time.After(200 * time.Millisecond)
		case "/prompt":
			var body struct {
				Prompt map[string]any `json:"prompt"`
			}
			_ = json.NewDecoder(r.Body).Decode(&body)
			mu.Lock()
			submittedPrompt = body.Prompt
			mu.Unlock()
			_ = json.NewEncoder(w).Encode(map[string]any{"prompt_id": "pid-001"})
		case "/history/pid-001":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"pid-001": map[string]any{
					"status": map[string]any{"status_str": "success", "completed": true},
					"outputs": map[string]any{
						"9": map[string]any{
							"images": []map[string]any{
								{"filename": "ComfyUI_00001_.png", "subfolder": "2026-12-15", "type": "output"},
							},
						},
					},
				},
			})
		case "/view":
			w.Header().Set("Content-Type", "image/png")
			_, _ = w.Write(tinyPNG)
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	cfg := comfyProviderConfig{ID: "cp-1", Name: "Mock Comfy", BaseURL: srv.URL, APIKey: "secret-key-test"}
	prov := newComfyUIProvider(srv.Client())

	pingRes, err := prov.ping(context.Background(), cfg)
	if err != nil || !pingRes.OK || pingRes.DeviceName != "NVIDIA L4" {
		t.Fatalf("unexpected ping result: %+v err=%v", pingRes, err)
	}
	mu.Lock()
	authHeader := gotAuth
	mu.Unlock()
	if authHeader != "Bearer secret-key-test" {
		t.Fatalf("expected Authorization Bearer header, got %q", authHeader)
	}

	objRes, err := prov.fetchObjectInfo(context.Background(), cfg, []string{"KSampler"})
	if err != nil || objRes.TotalNodeTypes != 3 || len(objRes.ObjectInfo) != 1 {
		t.Fatalf("unexpected filtered object_info: %+v err=%v", objRes, err)
	}

	svc, err := newService(t.TempDir(), nil)
	if err != nil {
		t.Fatalf("newService failed: %v", err)
	}
	defer svc.dispose()
	svc.generation.comfyProvider = prov

	// Verify comfyWorkflows shard round-trip
	writePayload, _ := json.Marshal(map[string]any{"library": map[string]any{"version": 1, "workflows": []any{}}})
	if _, err := svc.dispatch("comfyWorkflows.write", writePayload); err != nil {
		t.Fatalf("comfyWorkflows.write failed: %v", err)
	}
	readRes, err := svc.dispatch("comfyWorkflows.read", nil)
	if err != nil || readRes == nil {
		t.Fatalf("comfyWorkflows.read failed: %+v err=%v", readRes, err)
	}

	// Run full ComfyUI generation via RPC with image upload + subfolder preservation
	dataURL := "data:image/png;base64," + base64.StdEncoding.EncodeToString(tinyPNG)
	createParams, _ := json.Marshal(map[string]any{
		"request": createComfyGenerationRequest{
			Provider:      cfg,
			WorkflowName:  "SDXL Demo",
			PromptSummary: "a sunny cat",
			PromptPayload: map[string]any{
				"1": map[string]any{"class_type": "LoadImage", "inputs": map[string]any{"image": "old.png"}},
				"3": map[string]any{"class_type": "KSampler", "inputs": map[string]any{"steps": 20}},
			},
			UploadImages: []comfyUploadImageInput{
				{Key: "1.image", NodeID: "1", InputName: "image", Name: "ref-cat.png", DataURL: dataURL},
			},
			AutoSave:          true,
			PreserveSubfolder: true,
			DebugMode:         true,
		},
	})
	createdRaw, err := svc.dispatch("generation.createComfy", createParams)
	if err != nil {
		t.Fatalf("generation.createComfy failed: %v", err)
	}
	taskObj := createdRaw.(map[string]any)["task"].(generationTask)

	// Wait for task completion
	deadline := time.Now().Add(5 * time.Second)
	var finalTask generationTask
	for time.Now().Before(deadline) {
		got, _ := svc.dispatch("generation.get", json.RawMessage(`{"taskId":"`+taskObj.ID+`"}`))
		finalTask = got.(map[string]any)["task"].(generationTask)
		if finalTask.Status == generationStatusSucceeded || finalTask.Status == generationStatusFailed {
			break
		}
		time.Sleep(30 * time.Millisecond)
	}
	if finalTask.Status != generationStatusSucceeded {
		t.Fatalf("expected succeeded ComfyUI task, got %+v", finalTask)
	}
	if !strings.HasPrefix(finalTask.SavedPath, "2026-12-15/") {
		t.Fatalf("expected date subfolder preserved in savedPath, got %q", finalTask.SavedPath)
	}

	// Verify outputImages.list discovers nested subfolder image & outputImages.read loads it!
	listRes, err := svc.dispatch("outputImages.list", nil)
	if err != nil {
		t.Fatalf("outputImages.list failed: %v", err)
	}
	paths := listRes.(map[string]any)["paths"].([]string)
	if len(paths) != 1 || paths[0] != finalTask.SavedPath {
		t.Fatalf("expected subfolder output in list, got %v", paths)
	}
	readImg, err := svc.dispatch("outputImages.read", json.RawMessage(`{"path":"`+finalTask.SavedPath+`"}`))
	if err != nil || !strings.HasPrefix(readImg.(map[string]any)["dataUrl"].(string), "data:image/png;base64,") {
		t.Fatalf("outputImages.read failed for nested path: %v %v", readImg, err)
	}

	mu.Lock()
	defer mu.Unlock()
	if uploadedFileName != "ref-cat.png" {
		t.Fatalf("expected uploaded ref-cat.png, got %q", uploadedFileName)
	}
	if submittedPrompt["1"].(map[string]any)["inputs"].(map[string]any)["image"] != "ref-cat.png" {
		t.Fatalf("expected injected uploaded filename in submitted prompt, got %+v", submittedPrompt["1"])
	}
}
