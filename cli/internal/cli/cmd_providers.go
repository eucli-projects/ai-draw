package cli

import (
	"fmt"
	"net/http"
	"net/url"
	"strings"
)

func (a *App) cmdProvider(opts globalOpts, sub []string) error {
	action, args, err := requireSubcommand("provider", sub)
	if err != nil {
		return err
	}
	switch action {
	case "list":
		return a.cmdProviderList(opts, args)
	case "get":
		return a.cmdProviderGet(opts, args)
	case "add":
		return a.cmdProviderAdd(opts, args)
	case "update":
		return a.cmdProviderUpdate(opts, args)
	case "use":
		return a.cmdProviderUse(opts, args)
	case "duplicate":
		return a.cmdProviderDuplicate(opts, args)
	case "delete":
		return a.cmdProviderDelete(opts, args)
	default:
		return usagef("未知 provider 子命令: %s", action)
	}
}

func (a *App) cmdProviderList(opts globalOpts, args []string) error {
	f, err := parseCommandFlags(args, flagSpec{boolFlags: map[string]bool{"reveal-secrets": true}})
	if err != nil {
		return err
	}
	path := "/api/v1/providers"
	if f.flag("reveal-secrets") {
		path += "?revealSecrets=true"
	}
	env, err := a.callJSON(opts, http.MethodGet, path, nil)
	if err != nil {
		return err
	}
	return a.printEnvelope(opts.jsonOut, env, func(m map[string]any) string {
		activeID := strVal(m, "activeProviderId")
		var b strings.Builder
		for _, raw := range sliceVal(m, "items") {
			item, _ := raw.(map[string]any)
			mark := " "
			if strVal(item, "id") == activeID {
				mark = "*"
			}
			fmt.Fprintf(&b, "%s %s | %s | %s | model=%s | %s\n",
				mark, strVal(item, "id"), strVal(item, "name"), strVal(item, "protocol"),
				strVal(item, "resolvedModel"), strVal(item, "baseUrl"))
		}
		return b.String()
	})
}

func (a *App) cmdProviderGet(opts globalOpts, args []string) error {
	f, err := parseCommandFlags(args, flagSpec{boolFlags: map[string]bool{"reveal-secrets": true}})
	if err != nil {
		return err
	}
	if len(f.positionals) < 1 {
		return usagef("provider get 需要指定供应商 ID、名称或 active")
	}
	path := "/api/v1/providers/" + url.PathEscape(f.positionals[0])
	if f.flag("reveal-secrets") {
		path += "?revealSecrets=true"
	}
	env, err := a.callJSON(opts, http.MethodGet, path, nil)
	if err != nil {
		return err
	}
	return a.printEnvelope(opts.jsonOut, env, func(m map[string]any) string {
		return fmt.Sprintf("ID: %s\n名称: %s\n协议: %s\n地址: %s\n模型: %s\n密钥: %s",
			strVal(m, "id"), strVal(m, "name"), strVal(m, "protocol"),
			strVal(m, "baseUrl"), strVal(m, "resolvedModel"), strVal(m, "apiKey"))
	})
}

func (a *App) cmdProviderAdd(opts globalOpts, args []string) error {
	f, err := parseCommandFlags(args, flagSpec{
		boolFlags:  map[string]bool{"set-active": true},
		multiFlags: map[string]bool{"models": true},
	})
	if err != nil {
		return err
	}
	if !f.has("name") || !f.has("base-url") {
		return usagef("provider add 需要 --name 与 --base-url")
	}
	apiKey, err := a.resolveTextInput(f.str("api-key"), f.str("api-key-file"), "API Key", false)
	if err != nil {
		return err
	}
	sysPrompt, err := a.resolveTextInput(f.str("chat-system-prompt"), f.str("chat-system-prompt-file"), "系统提示词", false)
	if err != nil {
		return err
	}
	body := map[string]any{
		"name":             f.str("name"),
		"baseUrl":          f.str("base-url"),
		"apiKey":           apiKey,
		"protocol":         f.str("protocol"),
		"models":           splitCSVFlags(f.list("models")),
		"model":            f.str("model"),
		"customModel":      f.str("custom-model"),
		"chatSystemPrompt": sysPrompt,
		"setActive":        f.flag("set-active"),
	}
	if f.has("expected-version") {
		body["expectedVersion"] = f.str("expected-version")
	}
	env, err := a.callJSON(opts, http.MethodPost, "/api/v1/providers", body)
	if err != nil {
		return err
	}
	return a.printEnvelope(opts.jsonOut, env, func(m map[string]any) string {
		return fmt.Sprintf("已新增绘图供应商：%s（%s）", strVal(m, "id"), strVal(m, "name"))
	})
}

func (a *App) cmdProviderUpdate(opts globalOpts, args []string) error {
	f, err := parseCommandFlags(args, flagSpec{
		multiFlags: map[string]bool{"models": true},
	})
	if err != nil {
		return err
	}
	if len(f.positionals) < 1 {
		return usagef("provider update 需要指定供应商 ID、名称或 active")
	}
	body := map[string]any{}
	if f.has("name") {
		body["name"] = f.str("name")
	}
	if f.has("base-url") {
		body["baseUrl"] = f.str("base-url")
	}
	if f.has("api-key") || f.has("api-key-file") {
		key, err := a.resolveTextInput(f.str("api-key"), f.str("api-key-file"), "API Key", false)
		if err != nil {
			return err
		}
		body["apiKey"] = key
	}
	if f.has("protocol") {
		body["protocol"] = f.str("protocol")
	}
	if len(f.list("models")) > 0 {
		body["models"] = splitCSVFlags(f.list("models"))
		body["replaceModels"] = true
	}
	if f.has("model") {
		body["model"] = f.str("model")
	}
	if f.has("custom-model") {
		body["customModel"] = f.str("custom-model")
	}
	if f.has("chat-system-prompt") || f.has("chat-system-prompt-file") {
		sp, err := a.resolveTextInput(f.str("chat-system-prompt"), f.str("chat-system-prompt-file"), "系统提示词", false)
		if err != nil {
			return err
		}
		body["chatSystemPrompt"] = sp
	}
	if f.has("expected-version") {
		body["expectedVersion"] = f.str("expected-version")
	}
	env, err := a.callJSON(opts, http.MethodPatch, "/api/v1/providers/"+url.PathEscape(f.positionals[0]), body)
	if err != nil {
		return err
	}
	return a.printEnvelope(opts.jsonOut, env, func(m map[string]any) string {
		return fmt.Sprintf("已更新绘图供应商：%s（%s）", strVal(m, "id"), strVal(m, "name"))
	})
}

func (a *App) cmdProviderUse(opts globalOpts, args []string) error {
	f, err := parseCommandFlags(args, flagSpec{})
	if err != nil {
		return err
	}
	if len(f.positionals) < 1 {
		return usagef("provider use 需要指定供应商 ID 或名称")
	}
	body := map[string]any{}
	if f.has("expected-version") {
		body["expectedVersion"] = f.str("expected-version")
	}
	env, err := a.callJSON(opts, http.MethodPost, "/api/v1/providers/"+url.PathEscape(f.positionals[0])+"/activate", body)
	if err != nil {
		return err
	}
	return a.printEnvelope(opts.jsonOut, env, func(m map[string]any) string {
		return fmt.Sprintf("已切换当前绘图供应商：%s（%s）", strVal(m, "id"), strVal(m, "name"))
	})
}

func (a *App) cmdProviderDuplicate(opts globalOpts, args []string) error {
	f, err := parseCommandFlags(args, flagSpec{boolFlags: map[string]bool{"set-active": true}})
	if err != nil {
		return err
	}
	if len(f.positionals) < 1 {
		return usagef("provider duplicate 需要指定源供应商 ID、名称或 active")
	}
	body := map[string]any{"name": f.str("name"), "setActive": f.flag("set-active")}
	env, err := a.callJSON(opts, http.MethodPost, "/api/v1/providers/"+url.PathEscape(f.positionals[0])+"/duplicate", body)
	if err != nil {
		return err
	}
	return a.printEnvelope(opts.jsonOut, env, func(m map[string]any) string {
		return fmt.Sprintf("已复制绘图供应商：%s（%s）", strVal(m, "id"), strVal(m, "name"))
	})
}

func (a *App) cmdProviderDelete(opts globalOpts, args []string) error {
	f, err := parseCommandFlags(args, flagSpec{
		boolFlags:  map[string]bool{"force": true, "dry-run": true},
		shortAlias: map[string]string{"f": "force"},
	})
	if err != nil {
		return err
	}
	if len(f.positionals) < 1 {
		return usagef("provider delete 需要指定供应商 ID 或名称")
	}
	body := map[string]any{"expectedVersion": f.str("expected-version"), "force": f.flag("force")}
	if f.flag("dry-run") {
		return a.emitDryRun(opts.jsonOut, "DELETE /api/v1/providers/"+f.positionals[0], body)
	}
	env, err := a.callJSON(opts, http.MethodDelete, "/api/v1/providers/"+url.PathEscape(f.positionals[0]), body)
	if err != nil {
		return err
	}
	return a.printEnvelope(opts.jsonOut, env, func(m map[string]any) string {
		return fmt.Sprintf("已删除绘图供应商：%s", strVal(m, "deletedId"))
	})
}

// ==================== ComfyUI Providers ====================

func (a *App) cmdComfyProvider(opts globalOpts, sub []string) error {
	action, args, err := requireSubcommand("comfy-provider", sub)
	if err != nil {
		return err
	}
	switch action {
	case "list":
		return a.cmdComfyProviderList(opts, args)
	case "get":
		return a.cmdComfyProviderGet(opts, args)
	case "add":
		return a.cmdComfyProviderAdd(opts, args)
	case "update":
		return a.cmdComfyProviderUpdate(opts, args)
	case "use":
		return a.cmdComfyProviderUse(opts, args)
	case "delete":
		return a.cmdComfyProviderDelete(opts, args)
	case "ping":
		return a.cmdComfyProviderPing(opts, args)
	case "object-info":
		return a.cmdComfyProviderObjectInfo(opts, args)
	default:
		return usagef("未知 comfy-provider 子命令: %s", action)
	}
}

func (a *App) cmdComfyProviderList(opts globalOpts, args []string) error {
	f, err := parseCommandFlags(args, flagSpec{boolFlags: map[string]bool{"reveal-secrets": true}})
	if err != nil {
		return err
	}
	path := "/api/v1/comfy/providers"
	if f.flag("reveal-secrets") {
		path += "?revealSecrets=true"
	}
	env, err := a.callJSON(opts, http.MethodGet, path, nil)
	if err != nil {
		return err
	}
	return a.printEnvelope(opts.jsonOut, env, func(m map[string]any) string {
		activeID := strVal(m, "activeComfyProviderId")
		var b strings.Builder
		for _, raw := range sliceVal(m, "items") {
			item, _ := raw.(map[string]any)
			mark := " "
			if strVal(item, "id") == activeID {
				mark = "*"
			}
			fmt.Fprintf(&b, "%s %s | %s | %s\n", mark, strVal(item, "id"), strVal(item, "name"), strVal(item, "baseUrl"))
		}
		return b.String()
	})
}

func (a *App) cmdComfyProviderGet(opts globalOpts, args []string) error {
	f, err := parseCommandFlags(args, flagSpec{boolFlags: map[string]bool{"reveal-secrets": true}})
	if err != nil {
		return err
	}
	target := "active"
	if len(f.positionals) > 0 {
		target = f.positionals[0]
	}
	path := "/api/v1/comfy/providers/" + url.PathEscape(target)
	if f.flag("reveal-secrets") {
		path += "?revealSecrets=true"
	}
	env, err := a.callJSON(opts, http.MethodGet, path, nil)
	if err != nil {
		return err
	}
	return a.printEnvelope(opts.jsonOut, env, func(m map[string]any) string {
		return fmt.Sprintf("ID: %s\n名称: %s\n地址: %s\n密钥: %s",
			strVal(m, "id"), strVal(m, "name"), strVal(m, "baseUrl"), strVal(m, "apiKey"))
	})
}

func (a *App) cmdComfyProviderAdd(opts globalOpts, args []string) error {
	f, err := parseCommandFlags(args, flagSpec{boolFlags: map[string]bool{"set-active": true}})
	if err != nil {
		return err
	}
	if !f.has("name") || !f.has("base-url") {
		return usagef("comfy-provider add 需要 --name 与 --base-url")
	}
	apiKey, err := a.resolveTextInput(f.str("api-key"), f.str("api-key-file"), "API Key", false)
	if err != nil {
		return err
	}
	body := map[string]any{
		"name":      f.str("name"),
		"baseUrl":   f.str("base-url"),
		"apiKey":    apiKey,
		"setActive": f.flag("set-active"),
	}
	if f.has("expected-version") {
		body["expectedVersion"] = f.str("expected-version")
	}
	env, err := a.callJSON(opts, http.MethodPost, "/api/v1/comfy/providers", body)
	if err != nil {
		return err
	}
	return a.printEnvelope(opts.jsonOut, env, func(m map[string]any) string {
		return fmt.Sprintf("已新增 ComfyUI 供应商：%s（%s）", strVal(m, "id"), strVal(m, "name"))
	})
}

func (a *App) cmdComfyProviderUpdate(opts globalOpts, args []string) error {
	f, err := parseCommandFlags(args, flagSpec{})
	if err != nil {
		return err
	}
	if len(f.positionals) < 1 {
		return usagef("comfy-provider update 需要指定 ID、名称或 active")
	}
	body := map[string]any{}
	if f.has("name") {
		body["name"] = f.str("name")
	}
	if f.has("base-url") {
		body["baseUrl"] = f.str("base-url")
	}
	if f.has("api-key") || f.has("api-key-file") {
		key, err := a.resolveTextInput(f.str("api-key"), f.str("api-key-file"), "API Key", false)
		if err != nil {
			return err
		}
		body["apiKey"] = key
	}
	if f.has("expected-version") {
		body["expectedVersion"] = f.str("expected-version")
	}
	env, err := a.callJSON(opts, http.MethodPatch, "/api/v1/comfy/providers/"+url.PathEscape(f.positionals[0]), body)
	if err != nil {
		return err
	}
	return a.printEnvelope(opts.jsonOut, env, func(m map[string]any) string {
		return fmt.Sprintf("已更新 ComfyUI 供应商：%s（%s）", strVal(m, "id"), strVal(m, "name"))
	})
}

func (a *App) cmdComfyProviderUse(opts globalOpts, args []string) error {
	f, err := parseCommandFlags(args, flagSpec{})
	if err != nil {
		return err
	}
	if len(f.positionals) < 1 {
		return usagef("comfy-provider use 需要指定 ID 或名称")
	}
	env, err := a.callJSON(opts, http.MethodPost, "/api/v1/comfy/providers/"+url.PathEscape(f.positionals[0])+"/activate", map[string]any{})
	if err != nil {
		return err
	}
	return a.printEnvelope(opts.jsonOut, env, func(m map[string]any) string {
		return fmt.Sprintf("已切换当前 ComfyUI 供应商：%s（%s）", strVal(m, "id"), strVal(m, "name"))
	})
}

func (a *App) cmdComfyProviderDelete(opts globalOpts, args []string) error {
	f, err := parseCommandFlags(args, flagSpec{
		boolFlags:  map[string]bool{"force": true, "dry-run": true},
		shortAlias: map[string]string{"f": "force"},
	})
	if err != nil {
		return err
	}
	if len(f.positionals) < 1 {
		return usagef("comfy-provider delete 需要指定 ID 或名称")
	}
	body := map[string]any{"expectedVersion": f.str("expected-version"), "force": f.flag("force")}
	if f.flag("dry-run") {
		return a.emitDryRun(opts.jsonOut, "DELETE /api/v1/comfy/providers/"+f.positionals[0], body)
	}
	env, err := a.callJSON(opts, http.MethodDelete, "/api/v1/comfy/providers/"+url.PathEscape(f.positionals[0]), body)
	if err != nil {
		return err
	}
	return a.printEnvelope(opts.jsonOut, env, func(m map[string]any) string {
		return fmt.Sprintf("已删除 ComfyUI 供应商：%s", strVal(m, "deletedId"))
	})
}

func (a *App) cmdComfyProviderPing(opts globalOpts, args []string) error {
	f, err := parseCommandFlags(args, flagSpec{})
	if err != nil {
		return err
	}
	target := "active"
	if len(f.positionals) > 0 {
		target = f.positionals[0]
	}
	env, err := a.callJSON(opts, http.MethodPost, "/api/v1/comfy/providers/"+url.PathEscape(target)+"/ping", map[string]any{})
	if err != nil {
		return err
	}
	return a.printEnvelope(opts.jsonOut, env, func(m map[string]any) string {
		if !boolVal(m, "ok") {
			return fmt.Sprintf("ComfyUI 不可达：%s（%dms）", strVal(m, "message"), intVal(m, "latencyMs"))
		}
		return fmt.Sprintf("ComfyUI 连通正常：版本=%s | 设备=%s | 队列=%d | 延迟=%dms",
			strVal(m, "comfyVersion"), strVal(m, "deviceName"), intVal(m, "queueRemaining"), intVal(m, "latencyMs"))
	})
}

func (a *App) cmdComfyProviderObjectInfo(opts globalOpts, args []string) error {
	f, err := parseCommandFlags(args, flagSpec{multiFlags: map[string]bool{"node-types": true}})
	if err != nil {
		return err
	}
	target := "active"
	if len(f.positionals) > 0 {
		target = f.positionals[0]
	}
	body := map[string]any{"nodeTypes": splitCSVFlags(f.list("node-types"))}
	env, err := a.callJSON(opts, http.MethodPost, "/api/v1/comfy/providers/"+url.PathEscape(target)+"/object-info", body)
	if err != nil {
		return err
	}
	return a.printEnvelope(opts.jsonOut, env, func(m map[string]any) string {
		return fmt.Sprintf("已获取 ComfyUI 节点说明书：共 %d 种节点类型", intVal(m, "totalNodeTypes"))
	})
}
