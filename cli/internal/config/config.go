// Package config 管理 fw-aidraw 的纯便携连接配置（永远跟随可执行文件或显式 --config）。
package config

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

const (
	DefaultHost   = "127.0.0.1"
	DefaultPort   = 18768
	EnvConfigPath = "FW_AIDRAW_CONFIG"
	EnvHost       = "FW_AIDRAW_HOST"
	EnvPort       = "FW_AIDRAW_PORT"
	EnvKey        = "FW_AIDRAW_KEY"
	minKeyLen     = 16
	maxKeyLen     = 256
)

var ErrNotFound = errors.New("config file not found")

type Config struct {
	Host   string `json:"host"`
	Port   int    `json:"port"`
	APIKey string `json:"apiKey"`
}

func PathForExecutable(exePath string) string {
	return filepath.Join(filepath.Dir(exePath), "config.json")
}

func DefaultPath() (string, error) {
	exe, err := os.Executable()
	if err != nil {
		return "", fmt.Errorf("定位可执行文件路径失败: %w", err)
	}
	return PathForExecutable(exe), nil
}

func ResolvePath(explicit string) (string, error) {
	if trimmed := strings.TrimSpace(explicit); trimmed != "" {
		return trimmed, nil
	}
	if fromEnv := strings.TrimSpace(os.Getenv(EnvConfigPath)); fromEnv != "" {
		return fromEnv, nil
	}
	return DefaultPath()
}

func Validate(cfg Config) (Config, error) {
	out := Config{
		Host:   strings.TrimSpace(cfg.Host),
		Port:   cfg.Port,
		APIKey: strings.TrimSpace(cfg.APIKey),
	}
	if out.Host == "" {
		out.Host = DefaultHost
	}
	if strings.ContainsAny(out.Host, " \t\r\n/\\") {
		return out, errors.New("host 格式无效")
	}
	if out.Port < 1 || out.Port > 65535 {
		return out, errors.New("port 必须是 1 到 65535 之间的整数")
	}
	if !IsValidKey(out.APIKey) {
		return out, errors.New("apiKey 必须为 16 到 256 位非空白可见 ASCII 字符")
	}
	return out, nil
}

func IsValidKey(key string) bool {
	if len(key) < minKeyLen || len(key) > maxKeyLen {
		return false
	}
	for i := 0; i < len(key); i++ {
		if key[i] < '!' || key[i] > '~' {
			return false
		}
	}
	return true
}

func Load(path string) (Config, error) {
	raw, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return Config{}, fmt.Errorf("%w: %s", ErrNotFound, path)
	}
	if err != nil {
		return Config{}, fmt.Errorf("读取配置文件失败: %w", err)
	}
	var cfg Config
	if err := json.Unmarshal(raw, &cfg); err != nil {
		return Config{}, fmt.Errorf("配置文件 JSON 解析失败: %w", err)
	}
	if strings.TrimSpace(cfg.Host) == "" {
		cfg.Host = DefaultHost
	}
	return Validate(cfg)
}

func Save(path string, cfg Config) error {
	validated, err := Validate(cfg)
	if err != nil {
		return err
	}
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return fmt.Errorf("创建配置目录失败: %w", err)
	}
	raw, err := json.MarshalIndent(validated, "", "  ")
	if err != nil {
		return err
	}
	raw = append(raw, '\n')
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, raw, 0o600); err != nil {
		return fmt.Errorf("写入临时配置失败: %w", err)
	}
	if err := os.Rename(tmp, path); err != nil {
		_ = os.Remove(tmp)
		return fmt.Errorf("保存配置文件失败: %w", err)
	}
	return nil
}

func Clear(path string) error {
	if err := os.Remove(path); err != nil && !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("清理配置文件失败: %w", err)
	}
	return nil
}

func MaskKey(key string) string {
	trimmed := strings.TrimSpace(key)
	if trimmed == "" {
		return ""
	}
	if len(trimmed) <= 8 {
		return "****"
	}
	return trimmed[:4] + "****" + trimmed[len(trimmed)-4:]
}

func (c Config) BaseURL() string {
	host := strings.TrimSpace(c.Host)
	if host == "" {
		host = DefaultHost
	}
	return fmt.Sprintf("http://%s:%d", host, c.Port)
}
