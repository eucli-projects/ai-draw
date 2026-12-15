package cli

import (
	"fmt"
	"net/http"
	"strings"

	"fast-window-ai-draw-cli/internal/config"
)

func (a *App) runConfig(opts globalOpts, sub []string) error {
	if hasHelpFlag(sub) {
		a.writeText(a.out, groupHelpText("config"))
		return nil
	}
	action, args, err := requireSubcommand("config", sub)
	if err != nil {
		return err
	}
	cfgPath, err := config.ResolvePath(opts.configPath)
	if err != nil {
		return &envError{msg: err.Error()}
	}
	switch action {
	case "set":
		return a.runConfigSet(opts.jsonOut, cfgPath, args)
	case "show":
		return a.runConfigShow(opts.jsonOut, cfgPath)
	case "clear":
		if err := config.Clear(cfgPath); err != nil {
			return &envError{msg: err.Error()}
		}
		if opts.jsonOut {
			a.emitJSON(map[string]any{"ok": true, "cleared": true, "path": cfgPath})
			return nil
		}
		a.writeText(a.out, fmt.Sprintf("已清理配置文件: %s\n", cfgPath))
		return nil
	default:
		return usagef("未知 config 子命令: %s（支持 set / show / clear）", action)
	}
}

func (a *App) runConfigSet(jsonOut bool, cfgPath string, args []string) error {
	f, err := parseCommandFlags(args, flagSpec{})
	if err != nil {
		return err
	}
	existing, _ := config.Load(cfgPath)
	cfg := config.Config{
		Host:   existing.Host,
		Port:   existing.Port,
		APIKey: existing.APIKey,
	}
	if cfg.Host == "" {
		cfg.Host = config.DefaultHost
	}
	if cfg.Port == 0 {
		cfg.Port = config.DefaultPort
	}
	if f.has("host") {
		cfg.Host = f.str("host")
	}
	if f.has("port") {
		n, err := parsePositiveInt(f.str("port"), "--port")
		if err != nil {
			return err
		}
		cfg.Port = n
	}
	if f.has("key") || f.has("key-file") {
		key, err := a.resolveTextInput(f.str("key"), f.str("key-file"), "访问 Key（--key 或 --key-file）", true)
		if err != nil {
			return err
		}
		cfg.APIKey = key
	}
	if err := config.Save(cfgPath, cfg); err != nil {
		return usagef("保存配置失败: %v", err)
	}
	if jsonOut {
		a.emitJSON(map[string]any{
			"ok":     true,
			"path":   cfgPath,
			"host":   cfg.Host,
			"port":   cfg.Port,
			"apiKey": config.MaskKey(cfg.APIKey),
		})
		return nil
	}
	a.writeText(a.out, fmt.Sprintf("配置已保存：%s（http://%s:%d，Key=%s）\n", cfgPath, cfg.Host, cfg.Port, config.MaskKey(cfg.APIKey)))
	return nil
}

func (a *App) runConfigShow(jsonOut bool, cfgPath string) error {
	cfg, err := config.Load(cfgPath)
	if err != nil {
		if jsonOut {
			a.emitJSON(map[string]any{"ok": true, "configured": false, "path": cfgPath})
			return nil
		}
		a.writeText(a.out, fmt.Sprintf("尚未配置连接（%s）。请运行 fw-aidraw config set --port 18768 --key-file -\n", cfgPath))
		return nil
	}
	if jsonOut {
		a.emitJSON(map[string]any{
			"ok":         true,
			"configured": true,
			"path":       cfgPath,
			"host":       cfg.Host,
			"port":       cfg.Port,
			"apiKey":     config.MaskKey(cfg.APIKey),
		})
		return nil
	}
	a.writeText(a.out, fmt.Sprintf("配置文件: %s\n连接地址: http://%s:%d\n访问 Key: %s\n", cfgPath, cfg.Host, cfg.Port, config.MaskKey(cfg.APIKey)))
	return nil
}

func (a *App) cmdHealth(opts globalOpts, _ []string) error {
	env, err := a.callJSON(opts, http.MethodGet, "/api/v1/health", nil)
	if err != nil {
		return err
	}
	return a.printEnvelope(opts.jsonOut, env, func(m map[string]any) string {
		c := mapVal(m, "counts")
		return fmt.Sprintf(
			"服务正常：%s (api v%d)\n输出目录: %s\n资源统计: 供应商=%d | ComfyUI=%d | 工作流=%d | 提示词=%d | 参考图=%d | 出图=%d | 运行中任务=%d",
			strVal(m, "service"), intVal(m, "apiVersion"), strVal(m, "outputDir"),
			intVal(c, "providers"), intVal(c, "comfyProviders"), intVal(c, "workflows"),
			intVal(c, "prompts"), intVal(c, "refImages"), intVal(c, "outputImages"), intVal(c, "runningTasks"),
		)
	})
}

func (a *App) cmdSettings(opts globalOpts, sub []string) error {
	action, args, err := requireSubcommand("settings", sub)
	if err != nil {
		return err
	}
	switch action {
	case "get":
		f, err := parseCommandFlags(args, flagSpec{boolFlags: map[string]bool{"reveal-secrets": true}})
		if err != nil {
			return err
		}
		path := "/api/v1/settings"
		if f.flag("reveal-secrets") {
			path += "?revealSecrets=true"
		}
		env, err := a.callJSON(opts, http.MethodGet, path, nil)
		if err != nil {
			return err
		}
		return a.printEnvelope(opts.jsonOut, env, func(m map[string]any) string {
			return fmt.Sprintf(
				"自动保存=%v | 压缩参考图=%v | 调试模式=%v | 界面模式=%s\n超时=%d秒 | 提示词历史上限=%d | 任务历史上限=%d\n当前供应商=%s | 当前ComfyUI=%s",
				boolVal(m, "autoSave"), boolVal(m, "shrinkRefImages"), boolVal(m, "debugMode"), strVal(m, "uiMode"),
				intVal(m, "requestTimeoutSec"), intVal(m, "promptHistoryLimit"), intVal(m, "taskHistoryLimit"),
				strVal(m, "activeProviderId"), strVal(m, "activeComfyProviderId"),
			)
		})
	case "set":
		return a.cmdSettingsSet(opts, args)
	default:
		return usagef("未知 settings 子命令: %s（支持 get / set）", action)
	}
}

func (a *App) cmdSettingsSet(opts globalOpts, args []string) error {
	f, err := parseCommandFlags(args, flagSpec{
		shortAlias: map[string]string{"v": "expected-version"},
	})
	if err != nil {
		return err
	}
	body := map[string]any{}
	if err := applyBoolField(body, "autoSave", f, "auto-save"); err != nil {
		return err
	}
	if err := applyBoolField(body, "shrinkRefImages", f, "shrink-ref"); err != nil {
		return err
	}
	if err := applyBoolField(body, "debugMode", f, "debug-mode"); err != nil {
		return err
	}
	if f.has("ui-mode") {
		body["uiMode"] = strings.TrimSpace(f.str("ui-mode"))
	}
	if err := applyIntField(body, "promptHistoryLimit", f, "prompt-history-limit"); err != nil {
		return err
	}
	if err := applyIntField(body, "taskHistoryLimit", f, "task-history-limit"); err != nil {
		return err
	}
	if err := applyIntField(body, "requestTimeoutSec", f, "request-timeout"); err != nil {
		return err
	}
	if len(body) == 0 {
		return usagef("settings set 至少需指定一个要修改的配置项")
	}
	if f.has("expected-version") {
		body["expectedVersion"] = f.str("expected-version")
	}
	env, err := a.callJSON(opts, http.MethodPatch, "/api/v1/settings", body)
	if err != nil {
		return err
	}
	return a.printEnvelope(opts.jsonOut, env, func(_ map[string]any) string {
		return "全局设置已更新"
	})
}

func applyBoolField(body map[string]any, jsonKey string, f *parsedFlags, flagName string) error {
	if !f.has(flagName) {
		return nil
	}
	b, err := parseBoolStrict(f.str(flagName), "--"+flagName)
	if err != nil {
		return err
	}
	body[jsonKey] = b
	return nil
}

func applyIntField(body map[string]any, jsonKey string, f *parsedFlags, flagName string) error {
	if !f.has(flagName) {
		return nil
	}
	n, err := parsePositiveInt(f.str(flagName), "--"+flagName)
	if err != nil {
		return err
	}
	body[jsonKey] = n
	return nil
}
