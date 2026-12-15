package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
)

const externalAPIPrefix = "/api/v1/"

type externalEnvelope struct {
	OK             bool   `json:"ok"`
	Code           string `json:"code,omitempty"`
	Error          string `json:"error,omitempty"`
	Version        string `json:"version,omitempty"`
	CurrentVersion string `json:"currentVersion,omitempty"`
	Data           any    `json:"data,omitempty"`
}

func (svc *service) externalRouter() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		if !svc.external.authorized(r) {
			writeExtError(w, http.StatusUnauthorized, errorUnauthorized, "访问 Key 无效或缺失，请检查 CLI 连接配置")
			return
		}
		rel, ok := strings.CutPrefix(r.URL.Path, externalAPIPrefix)
		if !ok || rel == "" {
			writeExtError(w, http.StatusNotFound, errorNotFound, "未提供该接口路径")
			return
		}
		segments := splitEscapedPath(rel)
		if len(segments) == 0 {
			writeExtError(w, http.StatusNotFound, errorNotFound, "未提供该接口路径")
			return
		}
		svc.dispatchExternalRoute(w, r, segments)
	})
}

func (svc *service) dispatchExternalRoute(w http.ResponseWriter, r *http.Request, segs []string) {
	switch segs[0] {
	case "health":
		svc.handleExtHealth(w, r, segs)
	case "settings":
		svc.handleExtSettings(w, r, segs)
	case "prompt-history":
		svc.handleExtPromptHistory(w, r, segs)
	case "providers":
		svc.handleExtProviders(w, r, segs)
	case "comfy":
		svc.handleExtComfy(w, r, segs)
	case "workflows":
		svc.handleExtWorkflows(w, r, segs)
	case "prompt-library":
		svc.handleExtPromptLibrary(w, r, segs)
	case "ref-library":
		svc.handleExtRefLibrary(w, r, segs)
	case "outputs":
		svc.handleExtOutputs(w, r, segs)
	case "generate":
		svc.handleExtGenerate(w, r, segs)
	case "tasks":
		svc.handleExtTasks(w, r, segs)
	case "task-history":
		svc.handleExtTaskHistory(w, r, segs)
	default:
		writeExtError(w, http.StatusNotFound, errorNotFound, "未知接口路径: "+r.URL.Path)
	}
}

func splitEscapedPath(rel string) []string {
	parts := strings.Split(strings.Trim(rel, "/"), "/")
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		if p == "" {
			continue
		}
		if decoded, err := url.PathUnescape(p); err == nil {
			out = append(out, decoded)
		} else {
			out = append(out, p)
		}
	}
	return out
}

func writeExtJSON(w http.ResponseWriter, status int, env externalEnvelope) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(env)
}

func writeExtOK(w http.ResponseWriter, version string, data any) {
	writeExtJSON(w, http.StatusOK, externalEnvelope{
		OK:      true,
		Version: version,
		Data:    data,
	})
}

func writeExtError(w http.ResponseWriter, status int, code string, msg string) {
	writeExtJSON(w, status, externalEnvelope{
		OK:    false,
		Code:  code,
		Error: msg,
	})
}

func writeExtConflict(w http.ResponseWriter, currentVersion string) {
	writeExtJSON(w, http.StatusConflict, externalEnvelope{
		OK:             false,
		Code:           errorVersionConflict,
		Error:          "数据版本已变更，请重新查询后携带最新 expectedVersion 重试",
		CurrentVersion: currentVersion,
	})
}

func writeExtMethodNotAllowed(w http.ResponseWriter, allowed ...string) {
	w.Header().Set("Allow", strings.Join(allowed, ", "))
	writeExtError(w, http.StatusMethodNotAllowed, errorBadRequest, "不支持的请求方法，允许: "+strings.Join(allowed, ", "))
}

func writeExtDirectError(w http.ResponseWriter, err error) {
	var d directError
	if errors.As(err, &d) {
		switch d.Code {
		case errorBadRequest, errorImageInvalid:
			writeExtError(w, http.StatusBadRequest, d.Code, d.Message)
		case errorNotFound, errorTaskNotFound:
			writeExtError(w, http.StatusNotFound, d.Code, d.Message)
		case errorVersionConflict:
			writeExtError(w, http.StatusConflict, d.Code, d.Message)
		case errorUnauthorized:
			writeExtError(w, http.StatusUnauthorized, d.Code, d.Message)
		default:
			writeExtError(w, http.StatusInternalServerError, d.Code, d.Message)
		}
		return
	}
	writeExtError(w, http.StatusInternalServerError, errorInternal, err.Error())
}

func decodeExtBody(w http.ResponseWriter, r *http.Request, maxBytes int64, dst any) bool {
	if r.Body == nil {
		return true
	}
	raw, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxBytes))
	if err != nil {
		var maxErr *http.MaxBytesError
		if errors.As(err, &maxErr) {
			writeExtError(w, http.StatusRequestEntityTooLarge, errorBadRequest, fmt.Sprintf("请求体超过限制（%d 字节）", maxBytes))
			return false
		}
		writeExtError(w, http.StatusBadRequest, errorBadRequest, "读取请求体失败: "+err.Error())
		return false
	}
	if len(strings.TrimSpace(string(raw))) == 0 {
		return true
	}
	if err := json.Unmarshal(raw, dst); err != nil {
		writeExtError(w, http.StatusBadRequest, errorBadRequest, "请求体 JSON 格式无效: "+err.Error())
		return false
	}
	return true
}

func checkOptionalExpectedVersion(w http.ResponseWriter, expected string, current string) bool {
	if strings.TrimSpace(expected) == "" {
		return true
	}
	if matchesExpectedVersion(expected, current) {
		return true
	}
	writeExtConflict(w, current)
	return false
}

func requireVersionOrForce(w http.ResponseWriter, expected string, force bool, current string) bool {
	if strings.TrimSpace(expected) != "" {
		if !matchesExpectedVersion(expected, current) {
			writeExtConflict(w, current)
			return false
		}
		return true
	}
	if force {
		return true
	}
	writeExtError(w, http.StatusBadRequest, errorBadRequest, "破坏性或覆写操作必须提供 expectedVersion 或显式传 force=true")
	return false
}

func queryBool(r *http.Request, name string) bool {
	v := strings.ToLower(strings.TrimSpace(r.URL.Query().Get(name)))
	return v == "1" || v == "true" || v == "yes"
}
