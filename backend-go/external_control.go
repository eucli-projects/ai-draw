package main

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

const (
	externalAPIListenHost       = "127.0.0.1"
	defaultExternalControlPort  = 18768
	externalControlConfigFile   = "externalControl.json"
	externalAPIKeyPrefix        = "aidk_"
	externalAPIShutdownTimeout  = 5 * time.Second
	externalAPIMinKeyLen        = 16
	externalAPIMaxKeyLen        = 256
	externalAPIMaxJSONBytes     = 2 << 20
	externalAPIMaxUploadBytes   = 32 << 20
	externalAPIReadHeaderWait   = 10 * time.Second
)

type externalControlSettings struct {
	Enabled bool   `json:"enabled"`
	Port    int    `json:"port"`
	APIKey  string `json:"apiKey"`
}

type externalControlStatus struct {
	Enabled bool   `json:"enabled"`
	Running bool   `json:"running"`
	Address string `json:"address"`
	Port    int    `json:"port"`
	APIKey  string `json:"apiKey"`
	Error   string `json:"error"`
}

type externalAPIManager struct {
	ctrl sync.Mutex
	mu   sync.Mutex

	settings externalControlSettings
	server   *http.Server
	listener net.Listener
	lastErr  string
}

func defaultExternalControlSettings() externalControlSettings {
	return externalControlSettings{
		Enabled: false,
		Port:    defaultExternalControlPort,
		APIKey:  "",
	}
}

func newExternalAPIManager() *externalAPIManager {
	return &externalAPIManager{
		settings: defaultExternalControlSettings(),
	}
}

func generateExternalAPIKey() (string, error) {
	buf := make([]byte, 16)
	if _, err := rand.Read(buf); err != nil {
		return "", fmt.Errorf("生成访问 Key 失败: %w", err)
	}
	return externalAPIKeyPrefix + hex.EncodeToString(buf), nil
}

func isValidExternalAPIKey(key string) bool {
	if len(key) < externalAPIMinKeyLen || len(key) > externalAPIMaxKeyLen {
		return false
	}
	for i := 0; i < len(key); i++ {
		ch := key[i]
		if ch < '!' || ch > '~' {
			return false
		}
	}
	return true
}

func validateExternalControlSettings(cfg externalControlSettings) (externalControlSettings, error) {
	out := externalControlSettings{
		Enabled: cfg.Enabled,
		Port:    cfg.Port,
		APIKey:  strings.TrimSpace(cfg.APIKey),
	}
	if out.Port < 1 || out.Port > 65535 {
		return out, newDirectError(errorBadRequest, "监听端口必须是 1 到 65535 之间的整数")
	}
	if out.Enabled || out.APIKey != "" {
		if !isValidExternalAPIKey(out.APIKey) {
			return out, newDirectError(errorBadRequest, "访问 Key 必须为 16 到 256 位非空白可见 ASCII 字符")
		}
	}
	return out, nil
}

func (api *externalAPIManager) status() externalControlStatus {
	api.mu.Lock()
	defer api.mu.Unlock()
	st := externalControlStatus{
		Enabled: api.settings.Enabled,
		Port:    api.settings.Port,
		APIKey:  api.settings.APIKey,
		Error:   api.lastErr,
	}
	if api.server != nil && api.listener != nil {
		st.Running = true
		st.Address = api.listener.Addr().String()
	}
	return st
}

func (api *externalAPIManager) authorized(r *http.Request) bool {
	provided := extractExternalAPIKey(r)
	if provided == "" {
		return false
	}
	api.mu.Lock()
	expected := api.settings.APIKey
	running := api.server != nil
	api.mu.Unlock()
	if !running || expected == "" {
		return false
	}
	return subtle.ConstantTimeCompare([]byte(provided), []byte(expected)) == 1
}

func extractExternalAPIKey(r *http.Request) string {
	auth := strings.TrimSpace(r.Header.Get("Authorization"))
	if len(auth) > 7 && strings.EqualFold(auth[:7], "Bearer ") {
		if token := strings.TrimSpace(auth[7:]); token != "" {
			return token
		}
	}
	return strings.TrimSpace(r.Header.Get("X-API-Key"))
}

func (api *externalAPIManager) apply(cfg externalControlSettings, handler http.Handler) error {
	api.ctrl.Lock()
	defer api.ctrl.Unlock()

	if !cfg.Enabled {
		api.stopLocked(cfg, "")
		return nil
	}

	api.mu.Lock()
	samePortRunning := api.server != nil && api.listener != nil && api.settings.Port == cfg.Port
	api.mu.Unlock()
	if samePortRunning {
		api.mu.Lock()
		api.settings = cfg
		api.lastErr = ""
		api.mu.Unlock()
		return nil
	}

	addr := fmt.Sprintf("%s:%d", externalAPIListenHost, cfg.Port)
	listener, err := net.Listen("tcp", addr)
	if err != nil {
		api.stopLocked(cfg, fmt.Sprintf("监听 %s 失败: %v", addr, err))
		return fmt.Errorf("监听 %s 失败: %w", addr, err)
	}

	srv := &http.Server{
		Handler:           handler,
		ReadHeaderTimeout: externalAPIReadHeaderWait,
	}

	api.mu.Lock()
	prev := api.server
	api.settings = cfg
	api.server = srv
	api.listener = listener
	api.lastErr = ""
	api.mu.Unlock()

	go api.serve(srv, listener)
	if prev != nil {
		shutdownExternalHTTPServer(prev)
	}
	return nil
}

func (api *externalAPIManager) serve(srv *http.Server, listener net.Listener) {
	err := srv.Serve(listener)
	if err == nil || errors.Is(err, http.ErrServerClosed) {
		return
	}
	api.mu.Lock()
	defer api.mu.Unlock()
	if api.server != srv {
		return
	}
	api.server = nil
	api.listener = nil
	api.lastErr = fmt.Sprintf("外部控制服务异常退出: %v", err)
}

func (api *externalAPIManager) stopLocked(cfg externalControlSettings, errText string) {
	api.mu.Lock()
	prev := api.server
	api.settings = cfg
	api.server = nil
	api.listener = nil
	api.lastErr = errText
	api.mu.Unlock()

	if prev != nil {
		shutdownExternalHTTPServer(prev)
	}
}

func (api *externalAPIManager) shutdown() {
	api.ctrl.Lock()
	defer api.ctrl.Unlock()

	api.mu.Lock()
	prev := api.server
	api.server = nil
	api.listener = nil
	api.mu.Unlock()

	if prev != nil {
		shutdownExternalHTTPServer(prev)
	}
}

func shutdownExternalHTTPServer(srv *http.Server) {
	ctx, cancel := context.WithTimeout(context.Background(), externalAPIShutdownTimeout)
	defer cancel()
	_ = srv.Shutdown(ctx)
}

func (svc *service) externalControlConfigPath() string {
	return filepath.Join(svc.dataDir, externalControlConfigFile)
}

func (svc *service) readExternalControlConfig() externalControlSettings {
	raw, err := svc.store.read(svc.externalControlConfigPath())
	if err != nil || raw == nil {
		return defaultExternalControlSettings()
	}
	encoded, err := json.Marshal(raw)
	if err != nil {
		return defaultExternalControlSettings()
	}
	cfg := defaultExternalControlSettings()
	if err := json.Unmarshal(encoded, &cfg); err != nil {
		return defaultExternalControlSettings()
	}
	if cfg.Port < 1 || cfg.Port > 65535 {
		cfg.Port = defaultExternalControlPort
	}
	cfg.APIKey = strings.TrimSpace(cfg.APIKey)
	return cfg
}

func (svc *service) initExternalControl() {
	cfg := svc.readExternalControlConfig()
	validated, err := validateExternalControlSettings(cfg)
	if err != nil {
		svc.external.ctrl.Lock()
		svc.external.stopLocked(cfg, err.Error())
		svc.external.ctrl.Unlock()
		return
	}
	_ = svc.external.apply(validated, svc.externalRouter())
}

func (svc *service) externalControlStatusRPC() externalControlStatus {
	return svc.external.status()
}

func (svc *service) externalControlGenerateKeyRPC() (map[string]any, error) {
	key, err := generateExternalAPIKey()
	if err != nil {
		return nil, err
	}
	return map[string]any{"apiKey": key}, nil
}

func (svc *service) externalControlSaveRPC(params json.RawMessage) (externalControlStatus, error) {
	var draft externalControlSettings
	if err := decodeRequest(params, &draft); err != nil {
		return externalControlStatus{}, err
	}
	validated, err := validateExternalControlSettings(draft)
	if err != nil {
		return externalControlStatus{}, err
	}
	if err := svc.store.write(svc.externalControlConfigPath(), validated); err != nil {
		return externalControlStatus{}, newDirectError(errorStorageFailed, fmt.Sprintf("保存外部控制配置失败: %v", err))
	}
	if err := svc.external.apply(validated, svc.externalRouter()); err != nil {
		return svc.external.status(), newDirectError(errorInternal, err.Error())
	}
	return svc.external.status(), nil
}
