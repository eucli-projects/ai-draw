package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestPortableConfigRoundTripValidationAndMasking(t *testing.T) {
	dir := t.TempDir()
	cfgPath := filepath.Join(dir, "config.json")

	// Missing config returns ErrNotFound.
	if _, err := Load(cfgPath); err == nil {
		t.Fatalf("expected error loading missing config")
	}

	// Reject invalid port and short key.
	if err := Save(cfgPath, Config{Host: "127.0.0.1", Port: 0, APIKey: "aidk_test_aaaaaaaaaaaa"}); err == nil {
		t.Fatalf("expected error on port=0")
	}
	if err := Save(cfgPath, Config{Host: "127.0.0.1", Port: 18768, APIKey: "short"}); err == nil {
		t.Fatalf("expected error on short key")
	}

	// Valid save + load round-trip.
	want := Config{
		Host:   "127.0.0.1",
		Port:   18768,
		APIKey: "aidk_test_aaaaaaaaaaaaaaaaaaaaaaaa",
	}
	if err := Save(cfgPath, want); err != nil {
		t.Fatalf("Save failed: %v", err)
	}
	got, err := Load(cfgPath)
	if err != nil {
		t.Fatalf("Load failed: %v", err)
	}
	if got != want {
		t.Fatalf("mismatch: got %+v want %+v", got, want)
	}

	// MaskKey hides middle characters and never returns full secret.
	masked := MaskKey(want.APIKey)
	if masked == want.APIKey || strings.Contains(masked, "aaaaaaaaaaaaaaaa") {
		t.Fatalf("MaskKey leaked secret: %q", masked)
	}

	// Clear deletes config cleanly and is idempotent.
	if err := Clear(cfgPath); err != nil {
		t.Fatalf("Clear failed: %v", err)
	}
	if _, err := os.Stat(cfgPath); !os.IsNotExist(err) {
		t.Fatalf("config file should be removed after Clear")
	}
	if err := Clear(cfgPath); err != nil {
		t.Fatalf("second Clear should be idempotent: %v", err)
	}
}

func TestDefaultPathStaysNextToExecutable(t *testing.T) {
	exePath := filepath.Join(t.TempDir(), "fw-aidraw.exe")
	got := PathForExecutable(exePath)
	want := filepath.Join(filepath.Dir(exePath), "config.json")
	if got != want {
		t.Fatalf("expected portable path %q, got %q", want, got)
	}
}

func TestResolvePathPrecedenceCLIOverEnvOverDefault(t *testing.T) {
	envPath := filepath.Join(t.TempDir(), "env-config.json")
	cliPath := filepath.Join(t.TempDir(), "cli-config.json")
	t.Setenv(EnvConfigPath, envPath)

	gotEnv, err := ResolvePath("")
	if err != nil {
		t.Fatalf("ResolvePath env failed: %v", err)
	}
	if gotEnv != envPath {
		t.Fatalf("expected env path %q, got %q", envPath, gotEnv)
	}

	gotCLI, err := ResolvePath(cliPath)
	if err != nil {
		t.Fatalf("ResolvePath cli failed: %v", err)
	}
	if gotCLI != cliPath {
		t.Fatalf("expected cli path %q, got %q", cliPath, gotCLI)
	}
}
