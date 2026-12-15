package client

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const onePxPNGBase64 = "iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAQAAAC1HAwCAAAAC0lEQVR42mP8/x8AAwMCAO+/p9sAAAAASUVORK5CYII="

func TestClientAuthHeadersAndErrorMapping(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer aidk_secret_1234567890" {
			w.WriteHeader(http.StatusUnauthorized)
			_ = json.NewEncoder(w).Encode(map[string]any{"ok": false, "code": "UNAUTHORIZED", "error": "访问 Key 无效"})
			return
		}
		switch r.URL.Path {
		case "/api/v1/health":
			_ = json.NewEncoder(w).Encode(map[string]any{"ok": true, "data": map[string]any{"service": "ai-draw"}})
		case "/api/v1/missing":
			w.WriteHeader(http.StatusNotFound)
			_ = json.NewEncoder(w).Encode(map[string]any{"ok": false, "code": "NOT_FOUND", "error": "对象不存在"})
		case "/api/v1/conflict":
			w.WriteHeader(http.StatusConflict)
			_ = json.NewEncoder(w).Encode(map[string]any{
				"ok":             false,
				"code":           "VERSION_CONFLICT",
				"error":          "版本冲突",
				"currentVersion": "abcdef1234567890",
			})
		}
	}))
	defer srv.Close()

	c := New(srv.URL, "aidk_secret_1234567890", 0)
	env, err := c.DoJSON(context.Background(), "GET", "/api/v1/health", nil)
	if err != nil || !env.OK {
		t.Fatalf("health request failed: %v %+v", err, env)
	}

	_, err = c.DoJSON(context.Background(), "GET", "/api/v1/missing", nil)
	var apiErr *APIError
	if !errors.As(err, &apiErr) || apiErr.StatusCode != http.StatusNotFound {
		t.Fatalf("expected 404 APIError, got %v", err)
	}

	_, err = c.DoJSON(context.Background(), "POST", "/api/v1/conflict", map[string]any{})
	if !errors.As(err, &apiErr) || apiErr.StatusCode != http.StatusConflict || apiErr.CurrentVersion != "abcdef1234567890" {
		t.Fatalf("expected 409 APIError with CurrentVersion, got %v", err)
	}

	badAuth := New(srv.URL, "aidk_wrong_key_0000000", 0)
	_, err = badAuth.DoJSON(context.Background(), "GET", "/api/v1/health", nil)
	if !errors.As(err, &apiErr) || apiErr.StatusCode != http.StatusUnauthorized {
		t.Fatalf("expected 401 APIError, got %v", err)
	}
}

func TestReadLocalImageFileDetectsPNGDimensionsAndRejectsNonImage(t *testing.T) {
	dir := t.TempDir()
	pngPath := filepath.Join(dir, "tiny.png")
	raw, err := base64.StdEncoding.DecodeString(onePxPNGBase64)
	if err != nil {
		t.Fatalf("decode sample png: %v", err)
	}
	if err := os.WriteFile(pngPath, raw, 0o644); err != nil {
		t.Fatalf("write png: %v", err)
	}

	img, err := ReadImageFile(pngPath)
	if err != nil {
		t.Fatalf("ReadImageFile failed: %v", err)
	}
	if img.Name != "tiny.png" || img.Width != 1 || img.Height != 1 || !strings.HasPrefix(img.DataURL, "data:image/png;base64,") {
		t.Fatalf("unexpected image info: %+v", img)
	}

	txtPath := filepath.Join(dir, "notes.txt")
	if err := os.WriteFile(txtPath, []byte("plain text not an image"), 0o644); err != nil {
		t.Fatalf("write txt: %v", err)
	}
	if _, err := ReadImageFile(txtPath); err == nil {
		t.Fatalf("expected ReadImageFile to reject non-image text file")
	}
}
