//go:build integration

package main

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"testing"
)

func buildFWAiDrawBinary(t *testing.T) string {
	t.Helper()
	exeName := "fw-aidraw"
	if runtime.GOOS == "windows" {
		exeName += ".exe"
	}
	outPath := filepath.Join(t.TempDir(), exeName)
	cliDir := filepath.Join("..", "cli")
	cmd := exec.Command("go", "build", "-trimpath", "-o", outPath, "./cmd/fw-aidraw")
	cmd.Dir = cliDir
	output, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("build fw-aidraw failed: %v\n%s", err, string(output))
	}
	return outPath
}

func runCLI(t *testing.T, bin string, stdin string, args ...string) (int, string, string) {
	t.Helper()
	cmd := exec.Command(bin, args...)
	if stdin != "" {
		cmd.Stdin = strings.NewReader(stdin)
	}
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	err := cmd.Run()
	code := 0
	if err != nil {
		var exitErr *exec.ExitError
		if ok := asExitError(err, &exitErr); ok {
			code = exitErr.ExitCode()
		} else {
			t.Fatalf("exec %s %v failed: %v", bin, args, err)
		}
	}
	return code, stdout.String(), stderr.String()
}

func asExitError(err error, target **exec.ExitError) bool {
	if ee, ok := err.(*exec.ExitError); ok {
		*target = ee
		return true
	}
	return false
}

func parseCLIJSON(t *testing.T, raw string) map[string]any {
	t.Helper()
	var out map[string]any
	if err := json.Unmarshal([]byte(raw), &out); err != nil {
		t.Fatalf("parse CLI json failed: %v\nraw:\n%s", err, raw)
	}
	return out
}

func TestCLIWithAiDraw(t *testing.T) {
	bin := buildFWAiDrawBinary(t)

	// Stub OpenAI & ComfyUI upstreams.
	openaiStub := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"data": []map[string]any{{"b64_json": testPNGBase64}},
		})
	}))
	defer openaiStub.Close()

	samplePNG := writeTempPNG(t)
	comfyStub := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.URL.Path == "/system_stats":
			_ = json.NewEncoder(w).Encode(map[string]any{"system": map[string]any{"comfyui_version": "0.3.99"}})
		case r.URL.Path == "/queue":
			_ = json.NewEncoder(w).Encode(map[string]any{"queue_running": []any{}, "queue_pending": []any{}})
		case r.Method == "POST" && r.URL.Path == "/prompt":
			_ = json.NewEncoder(w).Encode(map[string]any{"prompt_id": "e2e-comfy-1"})
		case r.Method == "GET" && r.URL.Path == "/history/e2e-comfy-1":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"e2e-comfy-1": map[string]any{
					"status": map[string]any{"completed": true, "status_str": "success"},
					"outputs": map[string]any{
						"9": map[string]any{
							"images": []map[string]any{{"filename": "out.png", "subfolder": "", "type": "output"}},
						},
					},
				},
			})
		case r.Method == "GET" && r.URL.Path == "/view":
			w.Header().Set("Content-Type", "image/png")
			raw, _ := os.ReadFile(samplePNG)
			_, _ = w.Write(raw)
		default:
			http.NotFound(w, r)
		}
	}))
	defer comfyStub.Close()

	// Start isolated real ai-draw backend service with external control enabled.
	svc, _, _, key := startExternalTestService(t)
	status := toMap(t, mustDispatch(t, svc, "externalControl.status", nil))
	port := intNumber(status["port"])

	// 1. Version, --help, guide.
	code, out, errOut := runCLI(t, bin, "", "--version")
	if code != 0 || !strings.HasPrefix(strings.TrimSpace(out), "fw-aidraw ") {
		t.Fatalf("--version failed: code=%d out=%q err=%q", code, out, errOut)
	}
	code, out, errOut = runCLI(t, bin, "", "guide")
	if code != 0 || !strings.Contains(out, "generate") {
		t.Fatalf("guide failed: code=%d out=%q err=%q", code, out, errOut)
	}

	// 2. Portable config set via stdin (--key-file -) + masked config show + health.
	code, out, errOut = runCLI(t, bin, key, "config", "set", "--port", strconv.Itoa(port), "--key-file", "-")
	if code != 0 {
		t.Fatalf("config set failed: code=%d out=%q err=%q", code, out, errOut)
	}
	code, out, errOut = runCLI(t, bin, "", "config", "show")
	if code != 0 || strings.Contains(out, key) {
		t.Fatalf("config show must succeed and mask key: code=%d out=%q err=%q", code, out, errOut)
	}
	code, out, errOut = runCLI(t, bin, "", "--json", "health")
	if code != 0 || parseCLIJSON(t, out)["ok"] != true {
		t.Fatalf("health failed: code=%d out=%q err=%q", code, out, errOut)
	}

	// 3. Add provider, ComfyUI provider, workflow, prompt folder + prompt, ref folder + ref import.
	code, out, errOut = runCLI(t, bin, "", "--json", "provider", "add",
		"--name", "E2E生图源",
		"--base-url", openaiStub.URL,
		"--api-key", "sk-e2e-test-key",
		"--protocol", "images",
		"--model", "gpt-image-1",
		"--set-active",
	)
	if code != 0 {
		t.Fatalf("provider add failed: code=%d out=%q err=%q", code, out, errOut)
	}

	code, out, errOut = runCLI(t, bin, "", "--json", "comfy-provider", "add",
		"--name", "E2EComfy",
		"--base-url", comfyStub.URL,
		"--set-active",
	)
	if code != 0 {
		t.Fatalf("comfy-provider add failed: code=%d out=%q err=%q", code, out, errOut)
	}

	code, out, errOut = runCLI(t, bin, "", "--json", "comfy-provider", "ping", "active")
	if code != 0 || toMap(t, parseCLIJSON(t, out)["data"])["ok"] != true {
		t.Fatalf("comfy-provider ping failed: code=%d out=%q err=%q", code, out, errOut)
	}

	wfFile := filepath.Join(t.TempDir(), "wf.json")
	wfContent := `{"3":{"class_type":"KSampler","inputs":{"seed":7,"steps":12}},"6":{"class_type":"CLIPTextEncode","inputs":{"text":"cat"}}}`
	if err := os.WriteFile(wfFile, []byte(wfContent), 0o644); err != nil {
		t.Fatalf("write wf file: %v", err)
	}
	code, out, errOut = runCLI(t, bin, "", "--json", "workflow", "import",
		"--name", "E2E工作流",
		"--workflow-file", wfFile,
		"--set-active",
	)
	if code != 0 {
		t.Fatalf("workflow import failed: code=%d out=%q err=%q", code, out, errOut)
	}
	wfID := asString(toMap(t, parseCLIJSON(t, out)["data"])["id"])

	code, out, errOut = runCLI(t, bin, "", "--json", "prompt-folder", "add", "--name", "风景")
	if code != 0 {
		t.Fatalf("prompt-folder add failed: code=%d out=%q err=%q", code, out, errOut)
	}
	pfID := asString(toMap(t, parseCLIJSON(t, out)["data"])["id"])

	code, out, errOut = runCLI(t, bin, "雪山湖泊，金色晨光", "--json", "prompt", "add", "--folder", pfID, "--text-file", "-")
	if code != 0 {
		t.Fatalf("prompt add via stdin failed: code=%d out=%q err=%q", code, out, errOut)
	}

	code, out, errOut = runCLI(t, bin, "", "--json", "ref-folder", "add", "--name", "素材收藏")
	if code != 0 {
		t.Fatalf("ref-folder add failed: code=%d out=%q err=%q", code, out, errOut)
	}
	rfID := asString(toMap(t, parseCLIJSON(t, out)["data"])["id"])

	code, out, errOut = runCLI(t, bin, "", "--json", "ref", "import", samplePNG, "--folder", rfID)
	if code != 0 {
		t.Fatalf("ref import failed: code=%d out=%q err=%q", code, out, errOut)
	}
	refPath := asString(toMap(t, parseCLIJSON(t, out)["data"])["savedPath"])

	// 4. Generate normal image via CLI + --wait + --save-to!
	downloadedOut := filepath.Join(t.TempDir(), "downloaded.png")
	code, out, errOut = runCLI(t, bin, "", "--json", "generate", "normal",
		"--prompt", "清晨海边灯塔",
		"--ref", refPath,
		"--wait",
		"--save-to", downloadedOut,
	)
	if code != 0 {
		t.Fatalf("generate normal --wait failed: code=%d out=%q err=%q", code, out, errOut)
	}
	if _, err := os.Stat(downloadedOut); err != nil {
		t.Fatalf("expected --save-to output file created: %v", err)
	}

	// 5. Generate ComfyUI image via CLI + --wait!
	code, out, errOut = runCLI(t, bin, "", "--json", "generate", "comfy",
		"--workflow", wfID,
		"--param", "3.seed=-1",
		"--param", "6.text=sunset beach",
		"--wait",
	)
	if code != 0 {
		t.Fatalf("generate comfy --wait failed: code=%d out=%q err=%q", code, out, errOut)
	}

	// 6. Output gallery list + promote to ref library + export.
	code, out, errOut = runCLI(t, bin, "", "--json", "output", "list")
	if code != 0 {
		t.Fatalf("output list failed: code=%d out=%q err=%q", code, out, errOut)
	}
	outPaths := normalizeStringList(toMap(t, parseCLIJSON(t, out)["data"])["paths"])
	if len(outPaths) < 2 {
		t.Fatalf("expected at least 2 saved output images, got %v", outPaths)
	}
	code, out, errOut = runCLI(t, bin, "", "--json", "output", "to-ref", outPaths[0], "--folder", rfID)
	if code != 0 {
		t.Fatalf("output to-ref failed: code=%d out=%q err=%q", code, out, errOut)
	}

	// 7. Optimistic lock conflict exits with code 6!
	code, _, errOut = runCLI(t, bin, "", "prompt-folder", "delete", pfID, "--expected-version", "00000000deadbeef")
	if code != 6 {
		t.Fatalf("expected exit code 6 on version conflict, got %d (stderr=%q)", code, errOut)
	}
}
