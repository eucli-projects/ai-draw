package cli

import (
	"fmt"
	"net/http"
	"net/url"
	"path/filepath"
	"strings"
)

func (a *App) cmdWorkflow(opts globalOpts, sub []string) error {
	action, args, err := requireSubcommand("workflow", sub)
	if err != nil {
		return err
	}
	switch action {
	case "list":
		return a.cmdWorkflowList(opts, args)
	case "get":
		return a.cmdWorkflowGet(opts, args)
	case "import":
		return a.cmdWorkflowImport(opts, args)
	case "update":
		return a.cmdWorkflowUpdate(opts, args)
	case "set-param":
		return a.cmdWorkflowSetParam(opts, args)
	case "use":
		return a.cmdWorkflowUse(opts, args)
	case "delete":
		return a.cmdWorkflowDelete(opts, args)
	default:
		return usagef("未知 workflow 子命令: %s", action)
	}
}

func (a *App) cmdWorkflowList(opts globalOpts, args []string) error {
	f, err := parseCommandFlags(args, flagSpec{boolFlags: map[string]bool{"include-raw": true}})
	if err != nil {
		return err
	}
	path := "/api/v1/workflows"
	if f.flag("include-raw") {
		path += "?includeRaw=true"
	}
	env, err := a.callJSON(opts, http.MethodGet, path, nil)
	if err != nil {
		return err
	}
	return a.printEnvelope(opts.jsonOut, env, func(m map[string]any) string {
		activeID := strVal(m, "activeWorkflowId")
		items := sliceVal(m, "items")
		if len(items) == 0 {
			return "暂无已导入的 ComfyUI 工作流"
		}
		var b strings.Builder
		for _, raw := range items {
			item, _ := raw.(map[string]any)
			mark := " "
			if strVal(item, "id") == activeID {
				mark = "*"
			}
			fmt.Fprintf(&b, "%s %s | %s | 节点=%d 参数=%d\n",
				mark, strVal(item, "id"), strVal(item, "name"), intVal(item, "nodeCount"), intVal(item, "paramCount"))
		}
		return b.String()
	})
}

func (a *App) cmdWorkflowGet(opts globalOpts, args []string) error {
	f, err := parseCommandFlags(args, flagSpec{})
	if err != nil {
		return err
	}
	target := "active"
	if len(f.positionals) > 0 {
		target = f.positionals[0]
	}
	env, err := a.callJSON(opts, http.MethodGet, "/api/v1/workflows/"+url.PathEscape(target), nil)
	if err != nil {
		return err
	}
	return a.printEnvelope(opts.jsonOut, env, func(m map[string]any) string {
		var b strings.Builder
		fmt.Fprintf(&b, "ID: %s\n名称: %s\n说明: %s\n", strVal(m, "id"), strVal(m, "name"), strVal(m, "description"))
		vals := mapVal(m, "values")
		for _, raw := range sliceVal(m, "params") {
			p, _ := raw.(map[string]any)
			if !boolVal(p, "visible") {
				continue
			}
			key := strVal(p, "key")
			fmt.Fprintf(&b, "  %s (%s) = %v\n", key, strVal(p, "label"), vals[key])
		}
		return b.String()
	})
}

func (a *App) cmdWorkflowImport(opts globalOpts, args []string) error {
	f, err := parseCommandFlags(args, flagSpec{boolFlags: map[string]bool{"set-active": true}})
	if err != nil {
		return err
	}
	wfFile := f.str("workflow-file")
	if wfFile == "" && len(f.positionals) > 0 {
		wfFile = f.positionals[0]
	}
	if wfFile == "" {
		return usagef("workflow import 需要 --workflow-file <路径|->")
	}
	rawWF, err := a.loadJSONMapFromFile(wfFile)
	if err != nil {
		return err
	}
	name := f.str("name")
	if name == "" && wfFile != "-" {
		name = strings.TrimSuffix(filepath.Base(wfFile), filepath.Ext(wfFile))
	}
	body := map[string]any{
		"name":        name,
		"description": f.str("description"),
		"rawWorkflow": rawWF,
		"setActive":   f.flag("set-active"),
	}
	if f.has("expected-version") {
		body["expectedVersion"] = f.str("expected-version")
	}
	env, err := a.callJSON(opts, http.MethodPost, "/api/v1/workflows/import", body)
	if err != nil {
		return err
	}
	return a.printEnvelope(opts.jsonOut, env, func(m map[string]any) string {
		return fmt.Sprintf("已导入工作流：%s（%s，共 %d 个节点、%d 个参数）",
			strVal(m, "id"), strVal(m, "name"), intVal(m, "nodeCount"), intVal(m, "paramCount"))
	})
}

func (a *App) cmdWorkflowUpdate(opts globalOpts, args []string) error {
	f, err := parseCommandFlags(args, flagSpec{
		boolFlags:  map[string]bool{"replace-values": true},
		multiFlags: map[string]bool{"param": true},
	})
	if err != nil {
		return err
	}
	if len(f.positionals) < 1 {
		return usagef("workflow update 需要指定工作流 ID、名称或 active")
	}
	values := map[string]any{}
	if f.has("params-file") {
		loaded, err := a.loadJSONMapFromFile(f.str("params-file"))
		if err != nil {
			return err
		}
		for k, v := range loaded {
			values[k] = v
		}
	}
	kv, err := parseKeyValuePairs(f.list("param"))
	if err != nil {
		return err
	}
	for k, v := range kv {
		values[k] = v
	}

	body := map[string]any{"replaceValues": f.flag("replace-values")}
	if f.has("name") {
		body["name"] = f.str("name")
	}
	if f.has("description") {
		body["description"] = f.str("description")
	}
	if len(values) > 0 {
		body["values"] = values
	}
	if f.has("expected-version") {
		body["expectedVersion"] = f.str("expected-version")
	}
	env, err := a.callJSON(opts, http.MethodPatch, "/api/v1/workflows/"+url.PathEscape(f.positionals[0]), body)
	if err != nil {
		return err
	}
	return a.printEnvelope(opts.jsonOut, env, func(m map[string]any) string {
		return fmt.Sprintf("已更新工作流：%s（%s）", strVal(m, "id"), strVal(m, "name"))
	})
}

func (a *App) cmdWorkflowSetParam(opts globalOpts, args []string) error {
	f, err := parseCommandFlags(args, flagSpec{})
	if err != nil {
		return err
	}
	if len(f.positionals) < 3 {
		return usagef("workflow set-param 需要 <工作流ID|名称|active> <参数键> <参数值>")
	}
	body := map[string]any{
		"values": map[string]any{
			f.positionals[1]: parseTypedParamValue(f.positionals[2]),
		},
	}
	if f.has("expected-version") {
		body["expectedVersion"] = f.str("expected-version")
	}
	env, err := a.callJSON(opts, http.MethodPatch, "/api/v1/workflows/"+url.PathEscape(f.positionals[0]), body)
	if err != nil {
		return err
	}
	return a.printEnvelope(opts.jsonOut, env, func(m map[string]any) string {
		return fmt.Sprintf("已更新工作流 %s 参数 %s", strVal(m, "name"), f.positionals[1])
	})
}

func (a *App) cmdWorkflowUse(opts globalOpts, args []string) error {
	f, err := parseCommandFlags(args, flagSpec{})
	if err != nil {
		return err
	}
	if len(f.positionals) < 1 {
		return usagef("workflow use 需要指定工作流 ID 或名称")
	}
	env, err := a.callJSON(opts, http.MethodPost, "/api/v1/workflows/"+url.PathEscape(f.positionals[0])+"/activate", map[string]any{})
	if err != nil {
		return err
	}
	return a.printEnvelope(opts.jsonOut, env, func(m map[string]any) string {
		return fmt.Sprintf("已切换当前工作流：%s（%s）", strVal(m, "id"), strVal(m, "name"))
	})
}

func (a *App) cmdWorkflowDelete(opts globalOpts, args []string) error {
	f, err := parseCommandFlags(args, flagSpec{
		boolFlags:  map[string]bool{"force": true, "dry-run": true},
		shortAlias: map[string]string{"f": "force"},
	})
	if err != nil {
		return err
	}
	if len(f.positionals) < 1 {
		return usagef("workflow delete 需要指定工作流 ID 或名称")
	}
	body := map[string]any{"expectedVersion": f.str("expected-version"), "force": f.flag("force")}
	if f.flag("dry-run") {
		return a.emitDryRun(opts.jsonOut, "DELETE /api/v1/workflows/"+f.positionals[0], body)
	}
	env, err := a.callJSON(opts, http.MethodDelete, "/api/v1/workflows/"+url.PathEscape(f.positionals[0]), body)
	if err != nil {
		return err
	}
	return a.printEnvelope(opts.jsonOut, env, func(m map[string]any) string {
		return fmt.Sprintf("已删除工作流：%s", strVal(m, "deletedId"))
	})
}
