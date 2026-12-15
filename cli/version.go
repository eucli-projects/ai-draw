package release

import (
	_ "embed"
	"encoding/json"
	"errors"
	"strings"
)

//go:embed release.json
var metadata []byte

// Version 返回嵌入的 fw-aidraw 语义化版本号。
func Version() (string, error) {
	var info struct {
		Version string `json:"version"`
	}
	if err := json.Unmarshal(metadata, &info); err != nil {
		return "", err
	}
	v := strings.TrimSpace(info.Version)
	if v == "" {
		return "", errors.New("missing fw-aidraw version")
	}
	return v, nil
}
