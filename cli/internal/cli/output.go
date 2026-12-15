package cli

import (
	"encoding/json"
	"fmt"
	"strings"

	"fast-window-ai-draw-cli/internal/client"
)

func (a *App) printEnvelope(jsonOut bool, env client.Envelope, humanRenderer func(map[string]any) string) error {
	if jsonOut {
		payload := map[string]any{"ok": env.OK}
		if env.Version != "" {
			payload["version"] = env.Version
		}
		if len(env.Data) > 0 {
			var decoded any
			if err := json.Unmarshal(env.Data, &decoded); err == nil {
				payload["data"] = decoded
			}
		}
		raw, err := json.MarshalIndent(payload, "", "  ")
		if err != nil {
			return err
		}
		a.writeText(a.out, string(raw)+"\n")
		return nil
	}
	dataMap := decodeRawMap(env.Data)
	text := ""
	if humanRenderer != nil {
		text = humanRenderer(dataMap)
	}
	if strings.TrimSpace(text) == "" {
		raw, _ := json.MarshalIndent(dataMap, "", "  ")
		text = string(raw)
	}
	if !strings.HasSuffix(text, "\n") {
		text += "\n"
	}
	if env.Version != "" && !strings.Contains(text, env.Version[:minInt(8, len(env.Version))]) {
		text += fmt.Sprintf("version: %s\n", env.Version)
	}
	a.writeText(a.out, text)
	return nil
}

func decodeRawMap(raw json.RawMessage) map[string]any {
	if len(raw) == 0 {
		return map[string]any{}
	}
	var m map[string]any
	if err := json.Unmarshal(raw, &m); err != nil || m == nil {
		return map[string]any{}
	}
	return m
}

func strVal(m map[string]any, key string) string {
	if m == nil {
		return ""
	}
	v, ok := m[key]
	if !ok || v == nil {
		return ""
	}
	return fmt.Sprint(v)
}

func intVal(m map[string]any, key string) int {
	if m == nil {
		return 0
	}
	switch n := m[key].(type) {
	case float64:
		return int(n)
	case int:
		return n
	default:
		return 0
	}
}

func boolVal(m map[string]any, key string) bool {
	if m == nil {
		return false
	}
	b, _ := m[key].(bool)
	return b
}

func mapVal(m map[string]any, key string) map[string]any {
	if m == nil {
		return map[string]any{}
	}
	sub, _ := m[key].(map[string]any)
	if sub == nil {
		return map[string]any{}
	}
	return sub
}

func sliceVal(m map[string]any, key string) []any {
	if m == nil {
		return nil
	}
	s, _ := m[key].([]any)
	return s
}

func minInt(a, b int) int {
	if a < b {
		return a
	}
	return b
}
