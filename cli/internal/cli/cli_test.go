package cli

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

const cliTestPNGBase64 = "iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAQAAAC1HAwCAAAAC0lEQVR42mP8/x8AAwMCAO+/p9sAAAAASUVORK5CYII="
const cliTestPNGDataURL = "data:image/png;base64," + cliTestPNGBase64
const cliTestKey = "aidk_cli_unit_test_key_0123456789"

type fakeBackend struct {
	server *httptest.Server
	host   string
	port   int
	last   map[string]any
}

func newFakeBackend(t *testing.T) *fakeBackend {
	t.Helper()
	fb := &fakeBackend{}
	fb.server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer "+cliTestKey {
			w.WriteHeader(http.StatusUnauthorized)
			_ = json.NewEncoder(w).Encode(map[string]any{"ok": false, "code": "UNAUTHORIZED", "error": "访问 Key 无效"})
			return
		}
		var reqBody map[string]any
		_ = json.NewDecoder(r.Body).Decode(&reqBody)
		fb.last = map[string]any{"method": r.Method, "path": r.URL.Path, "query": r.URL.RawQuery, "body": reqBody}

		switch {
		case r.Method == "GET" && r.URL.Path == "/api/v1/health":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"ok": true,
				"data": map[string]any{
					"service":    "ai-draw",
					"apiVersion": 1,
					"outputDir":  "E:/outputs",
					"counts":     map[string]any{"providers": 1, "workflows": 1, "outputImages": 2},
				},
			})
		case r.Method == "GET" && r.URL.Path == "/api/v1/settings":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"ok":      true,
				"version": "1111111122222222333333334444444455555555666666667777777788888888",
				"data":    map[string]any{"autoSave": true, "debugMode": false, "requestTimeoutSec": 300},
			})
		case r.Method == "PATCH" && r.URL.Path == "/api/v1/settings":
			if reqBody["expectedVersion"] == "stale1234" {
				w.WriteHeader(http.StatusConflict)
				_ = json.NewEncoder(w).Encode(map[string]any{
					"ok":             false,
					"code":           "VERSION_CONFLICT",
					"error":          "版本已变更",
					"currentVersion": "1111111122222222",
				})
				return
			}
			_ = json.NewEncoder(w).Encode(map[string]any{"ok": true, "version": "22222222", "data": reqBody})
		case r.Method == "GET" && r.URL.Path == "/api/v1/providers/missing":
			w.WriteHeader(http.StatusNotFound)
			_ = json.NewEncoder(w).Encode(map[string]any{"ok": false, "code": "NOT_FOUND", "error": "供应商不存在"})
		case r.Method == "POST" && r.URL.Path == "/api/v1/generate/normal":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"ok": true,
				"data": map[string]any{
					"tasks": []map[string]any{{"id": "gen-1", "mode": "normal", "status": "pending", "prompt": reqBody["prompt"]}},
				},
			})
		case r.Method == "GET" && r.URL.Path == "/api/v1/tasks/gen-1/wait":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"ok": true,
				"data": map[string]any{
					"task": map[string]any{"id": "gen-1", "mode": "normal", "status": "succeeded", "savedPath": "out.png"},
				},
			})
		case r.Method == "GET" && r.URL.Path == "/api/v1/outputs/content":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"ok":   true,
				"data": map[string]any{"path": "out.png", "dataUrl": cliTestPNGDataURL},
			})
		default:
			_ = json.NewEncoder(w).Encode(map[string]any{"ok": true, "version": "aaaa1111", "data": map[string]any{"id": "obj-1", "savedPath": "saved.png"}})
		}
	}))
	t.Cleanup(func() { fb.server.Close() })
	u, _ := url.Parse(fb.server.URL)
	fb.host = u.Hostname()
	fb.port, _ = strconv.Atoi(u.Port())
	return fb
}

func execApp(stdin string, args ...string) (int, string, string) {
	var out, errOut bytes.Buffer
	app := New(strings.NewReader(stdin), &out, &errOut)
	code := app.Run(args)
	return code, out.String(), errOut.String()
}

func TestHelpVersionGuideAndExitCodes(t *testing.T) {
	code, out, _ := execApp("", "--version")
	if code != ExitOK || !strings.HasPrefix(strings.TrimSpace(out), "fw-aidraw ") {
		t.Fatalf("unexpected --version: code=%d out=%q", code, out)
	}

	code, out, _ = execApp("", "--help")
	if code != ExitOK || !strings.Contains(out, "generate") || !strings.Contains(out, "guide") {
		t.Fatalf("unexpected --help: code=%d out=%q", code, out)
	}

	code, out, _ = execApp("", "guide")
	if code != ExitOK || !strings.Contains(out, "overview") || !strings.Contains(out, "generate") {
		t.Fatalf("unexpected guide list: code=%d out=%q", code, out)
	}

	code, out, _ = execApp("", "guide", "generate")
	if code != ExitOK || !strings.Contains(out, "fw-aidraw generate") {
		t.Fatalf("unexpected guide generate: code=%d out=%q", code, out)
	}

	code, _, _ = execApp("", "guide", "nonexistent-topic")
	if code != ExitUsage {
		t.Fatalf("expected ExitUsage(2) for unknown guide topic, got %d", code)
	}

	// Missing config -> ExitEnv(3) with guidance, never auto-starts GUI.
	cfgPath := filepath.Join(t.TempDir(), "missing.json")
	code, _, errOut := execApp("", "--config", cfgPath, "health")
	if code != ExitEnv || !strings.Contains(errOut, "外部控制") {
		t.Fatalf("expected ExitEnv(3) with guidance when config missing, got code=%d err=%q", code, errOut)
	}
}

func TestConfigCommandsDualOutputErrorCodesAndFileChannels(t *testing.T) {
	fb := newFakeBackend(t)
	cfgPath := filepath.Join(t.TempDir(), "config.json")

	// Config set via stdin + masked config show.
	code, _, errOut := execApp(cliTestKey, "--config", cfgPath, "config", "set",
		"--host", fb.host, "--port", strconv.Itoa(fb.port), "--key-file", "-")
	if code != ExitOK {
		t.Fatalf("config set failed: code=%d err=%q", code, errOut)
	}
	code, out, _ := execApp("", "--config", cfgPath, "--json", "config", "show")
	if code != ExitOK || strings.Contains(out, cliTestKey) {
		t.Fatalf("config show --json must mask key: code=%d out=%q", code, out)
	}

	// Health JSON and text modes.
	code, out, _ = execApp("", "--config", cfgPath, "--json", "health")
	if code != ExitOK || !strings.Contains(out, `"service": "ai-draw"`) {
		t.Fatalf("health --json failed: code=%d out=%q", code, out)
	}
	code, out, _ = execApp("", "--config", cfgPath, "health")
	if code != ExitOK || !strings.Contains(out, "ai-draw") {
		t.Fatalf("health text failed: code=%d out=%q", code, out)
	}

	// Semantic exit codes: 401 -> ExitAuth(4), 404 -> ExitNotFound(5), 409 -> ExitConflict(6).
	code, _, _ = execApp("", "--config", cfgPath, "--key", "aidk_wrong_key_000000000000", "health")
	if code != ExitAuth {
		t.Fatalf("expected ExitAuth(4), got %d", code)
	}
	code, _, _ = execApp("", "--config", cfgPath, "provider", "get", "missing")
	if code != ExitNotFound {
		t.Fatalf("expected ExitNotFound(5), got %d", code)
	}
	code, _, _ = execApp("", "--config", cfgPath, "settings", "set", "--debug-mode", "true", "--expected-version", "stale1234")
	if code != ExitConflict {
		t.Fatalf("expected ExitConflict(6), got %d", code)
	}

	// --dry-run preview does not send request.
	fb.last = nil
	code, out, _ = execApp("一只水彩狐狸", "--config", cfgPath, "--json", "generate", "normal", "--prompt-file", "-", "--dry-run")
	if code != ExitOK || fb.last != nil || !strings.Contains(out, "一只水彩狐狸") {
		t.Fatalf("dry-run must preview without calling backend: code=%d out=%q last=%+v", code, out, fb.last)
	}

	// generate normal --prompt-file - --wait --save-to <file>
	savePath := filepath.Join(t.TempDir(), "result.png")
	code, out, errOut = execApp("一只水彩狐狸", "--config", cfgPath, "--json", "generate", "normal",
		"--prompt-file", "-", "--wait", "--save-to", savePath)
	if code != ExitOK {
		t.Fatalf("generate normal --wait failed: code=%d out=%q err=%q", code, out, errOut)
	}
	savedRaw, err := os.ReadFile(savePath)
	if err != nil || len(savedRaw) == 0 {
		t.Fatalf("expected saved png at %s: err=%v", savePath, err)
	}
	wantRaw, _ := base64.StdEncoding.DecodeString(cliTestPNGBase64)
	if !bytes.Equal(savedRaw, wantRaw) {
		t.Fatalf("saved png bytes mismatch")
	}

	// Config clear removes config file.
	code, _, errOut = execApp("", "--config", cfgPath, "config", "clear")
	if code != ExitOK {
		t.Fatalf("config clear failed: code=%d err=%q", code, errOut)
	}
	if _, err := os.Stat(cfgPath); !os.IsNotExist(err) {
		t.Fatalf("expected config removed after clear")
	}
}

func TestEnvConnectionOverridesPrecedenceAndValidation(t *testing.T) {
	fb := newFakeBackend(t)
	missingCfg := filepath.Join(t.TempDir(), "nonexistent.json")
	t.Setenv("FW_AIDRAW_CONFIG", missingCfg)
	t.Setenv("FW_AIDRAW_HOST", fb.host)
	t.Setenv("FW_AIDRAW_PORT", strconv.Itoa(fb.port))
	t.Setenv("FW_AIDRAW_KEY", cliTestKey)

	// Env alone connects without config.json.
	code, out, errOut := execApp("", "--json", "health")
	if code != ExitOK || !strings.Contains(out, `"service": "ai-draw"`) {
		t.Fatalf("env-only health failed: code=%d out=%q err=%q", code, out, errOut)
	}

	// CLI --key overrides FW_AIDRAW_KEY -> 401 ExitAuth.
	code, _, _ = execApp("", "--key", "aidk_cli_override_wrong_key", "health")
	if code != ExitAuth {
		t.Fatalf("expected CLI --key to override env and return ExitAuth(4), got %d", code)
	}

	// Invalid FW_AIDRAW_PORT fails fast with ExitEnv(3).
	t.Setenv("FW_AIDRAW_PORT", "not-a-port")
	code, _, errOut = execApp("", "health")
	if code != ExitEnv || !strings.Contains(errOut, "FW_AIDRAW_PORT") {
		t.Fatalf("expected invalid env port ExitEnv(3), got code=%d err=%q", code, errOut)
	}
}
