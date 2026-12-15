package cli

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"fast-window-ai-draw-cli/internal/client"
)

func (a *App) cmdGenerate(opts globalOpts, sub []string) error {
	action, args, err := requireSubcommand("generate", sub)
	if err != nil {
		return err
	}
	switch action {
	case "normal":
		return a.cmdGenerateNormal(opts, args)
	case "local-edit":
		return a.cmdGenerateLocalEdit(opts, args)
	case "comfy":
		return a.cmdGenerateComfy(opts, args)
	default:
		return usagef("未知 generate 子命令: %s（支持 normal / local-edit / comfy）", action)
	}
}

func (a *App) cmdGenerateNormal(opts globalOpts, args []string) error {
	f, err := parseCommandFlags(args, flagSpec{
		boolFlags:  map[string]bool{"wait": true, "dry-run": true},
		multiFlags: map[string]bool{"ref": true, "ref-file": true},
	})
	if err != nil {
		return err
	}
	prompt, err := a.resolveTextInput(f.str("prompt"), f.str("prompt-file"), "提示词（--prompt 或 --prompt-file）", true)
	if err != nil {
		return err
	}
	inlineRefs, err := loadInlineRefFiles(f.list("ref-file"))
	if err != nil {
		return err
	}
	body := map[string]any{
		"prompt":        prompt,
		"providerId":    f.str("provider"),
		"model":         f.str("model"),
		"refImagePaths": splitCSVFlags(f.list("ref")),
		"refImages":     inlineRefs,
	}
	if err := applyIntField(body, "batchCount", f, "batch"); err != nil {
		return err
	}
	if err := applyBoolField(body, "autoSave", f, "auto-save"); err != nil {
		return err
	}
	if err := applyBoolField(body, "shrinkRefImages", f, "shrink-ref"); err != nil {
		return err
	}
	if err := applyBoolField(body, "debugMode", f, "debug"); err != nil {
		return err
	}
	if err := applyIntField(body, "requestTimeoutSec", f, "request-timeout"); err != nil {
		return err
	}
	if f.flag("dry-run") {
		return a.emitDryRun(opts.jsonOut, "POST /api/v1/generate/normal", body)
	}

	env, err := a.callJSON(opts, http.MethodPost, "/api/v1/generate/normal", body)
	if err != nil {
		return err
	}
	if !f.flag("wait") {
		return a.printEnvelope(opts.jsonOut, env, renderTaskListSummary)
	}
	tasks := sliceVal(decodeRawMap(env.Data), "tasks")
	return a.waitAndPresentTasks(opts, extractTaskIDs(tasks), f.str("wait-timeout"), f.str("save-to"))
}

func (a *App) cmdGenerateLocalEdit(opts globalOpts, args []string) error {
	f, err := parseCommandFlags(args, flagSpec{
		boolFlags:  map[string]bool{"wait": true, "dry-run": true},
		multiFlags: map[string]bool{"ref": true, "ref-file": true},
	})
	if err != nil {
		return err
	}
	prompt, err := a.resolveTextInput(f.str("prompt"), f.str("prompt-file"), "提示词（--prompt 或 --prompt-file）", true)
	if err != nil {
		return err
	}
	cropPath := strings.TrimSpace(f.str("crop-file"))
	if cropPath == "" {
		return usagef("generate local-edit 需要 --crop-file <本地选区图片>")
	}
	cropImg, err := client.ReadImageFile(cropPath)
	if err != nil {
		return err
	}
	inlineRefs, err := loadInlineRefFiles(f.list("ref-file"))
	if err != nil {
		return err
	}
	body := map[string]any{
		"prompt":        prompt,
		"providerId":    f.str("provider"),
		"model":         f.str("model"),
		"refImagePaths": splitCSVFlags(f.list("ref")),
		"refImages":     inlineRefs,
		"cropImage": map[string]any{
			"name":    cropImg.Name,
			"dataUrl": cropImg.DataURL,
			"width":   cropImg.Width,
			"height":  cropImg.Height,
		},
	}
	if err := applyBoolField(body, "autoSave", f, "auto-save"); err != nil {
		return err
	}
	if err := applyIntField(body, "requestTimeoutSec", f, "request-timeout"); err != nil {
		return err
	}
	if f.flag("dry-run") {
		return a.emitDryRun(opts.jsonOut, "POST /api/v1/generate/local-edit", body)
	}

	env, err := a.callJSON(opts, http.MethodPost, "/api/v1/generate/local-edit", body)
	if err != nil {
		return err
	}
	if !f.flag("wait") {
		return a.printEnvelope(opts.jsonOut, env, renderSingleTaskSummary)
	}
	task := mapVal(decodeRawMap(env.Data), "task")
	return a.waitAndPresentTasks(opts, []string{strVal(task, "id")}, f.str("wait-timeout"), f.str("save-to"))
}

func (a *App) cmdGenerateComfy(opts globalOpts, args []string) error {
	f, err := parseCommandFlags(args, flagSpec{
		boolFlags:  map[string]bool{"wait": true, "dry-run": true},
		multiFlags: map[string]bool{"param": true, "upload-image": true, "upload-ref": true},
	})
	if err != nil {
		return err
	}
	overrides := map[string]any{}
	if f.has("params-file") {
		loaded, err := a.loadJSONMapFromFile(f.str("params-file"))
		if err != nil {
			return err
		}
		for k, v := range loaded {
			overrides[k] = v
		}
	}
	kv, err := parseKeyValuePairs(f.list("param"))
	if err != nil {
		return err
	}
	for k, v := range kv {
		overrides[k] = v
	}

	uploads, err := buildComfyUploadsFromFlags(f.list("upload-image"), f.list("upload-ref"))
	if err != nil {
		return err
	}
	body := map[string]any{
		"workflowId":      f.str("workflow"),
		"comfyProviderId": f.str("comfy-provider"),
		"paramOverrides":  overrides,
		"uploadImages":    uploads,
		"promptSummary":   f.str("summary"),
	}
	if err := applyBoolField(body, "autoSave", f, "auto-save"); err != nil {
		return err
	}
	if err := applyBoolField(body, "preserveSubfolder", f, "preserve-subfolder"); err != nil {
		return err
	}
	if err := applyIntField(body, "requestTimeoutSec", f, "request-timeout"); err != nil {
		return err
	}
	if f.flag("dry-run") {
		return a.emitDryRun(opts.jsonOut, "POST /api/v1/generate/comfy", body)
	}

	env, err := a.callJSON(opts, http.MethodPost, "/api/v1/generate/comfy", body)
	if err != nil {
		return err
	}
	if !f.flag("wait") {
		return a.printEnvelope(opts.jsonOut, env, renderSingleTaskSummary)
	}
	task := mapVal(decodeRawMap(env.Data), "task")
	return a.waitAndPresentTasks(opts, []string{strVal(task, "id")}, f.str("wait-timeout"), f.str("save-to"))
}

func loadInlineRefFiles(files []string) ([]map[string]any, error) {
	out := make([]map[string]any, 0, len(files))
	for _, p := range files {
		img, err := client.ReadImageFile(p)
		if err != nil {
			return nil, err
		}
		out = append(out, map[string]any{"name": img.Name, "dataUrl": img.DataURL})
	}
	return out, nil
}

func buildComfyUploadsFromFlags(fileFlags, refFlags []string) ([]map[string]any, error) {
	out := make([]map[string]any, 0, len(fileFlags)+len(refFlags))
	for _, spec := range fileFlags {
		key, localPath, ok := strings.Cut(spec, "=")
		key = strings.TrimSpace(key)
		localPath = strings.TrimSpace(localPath)
		if !ok || key == "" || localPath == "" {
			return nil, usagef("--upload-image 格式应为 nodeId.inputName=本地文件路径，收到 %q", spec)
		}
		img, err := client.ReadImageFile(localPath)
		if err != nil {
			return nil, err
		}
		out = append(out, map[string]any{"key": key, "name": img.Name, "dataUrl": img.DataURL})
	}
	for _, spec := range refFlags {
		key, refPath, ok := strings.Cut(spec, "=")
		key = strings.TrimSpace(key)
		refPath = strings.TrimSpace(refPath)
		if !ok || key == "" || refPath == "" {
			return nil, usagef("--upload-ref 格式应为 nodeId.inputName=参考图路径，收到 %q", spec)
		}
		out = append(out, map[string]any{"key": key, "name": filepath.Base(refPath), "refPath": refPath})
	}
	return out, nil
}

func extractTaskIDs(tasks []any) []string {
	ids := make([]string, 0, len(tasks))
	for _, raw := range tasks {
		if m, ok := raw.(map[string]any); ok {
			if id := strVal(m, "id"); id != "" {
				ids = append(ids, id)
			}
		}
	}
	return ids
}

func (a *App) waitAndPresentTasks(opts globalOpts, taskIDs []string, timeoutRaw string, saveTo string) error {
	waitSec := 300
	if strings.TrimSpace(timeoutRaw) != "" {
		n, err := parsePositiveInt(timeoutRaw, "--wait-timeout")
		if err != nil {
			return err
		}
		waitSec = n
	}
	c, err := a.connect(opts)
	if err != nil {
		return err
	}
	finished := make([]map[string]any, 0, len(taskIDs))
	savedFiles := make([]string, 0, len(taskIDs))
	failedErr := ""

	for i, id := range taskIDs {
		path := fmt.Sprintf("/api/v1/tasks/%s/wait?timeoutSec=%d", url.PathEscape(id), waitSec)
		if strings.TrimSpace(saveTo) != "" {
			path += "&includeImage=true"
		}
		env, err := c.DoJSONWithTimeout(context.Background(), http.MethodGet, path, nil, time.Duration(waitSec+15)*time.Second)
		if err != nil {
			return err
		}
		task := mapVal(decodeRawMap(env.Data), "task")
		if strings.TrimSpace(saveTo) != "" && strVal(task, "status") == "succeeded" {
			target := indexedSavePath(saveTo, i, len(taskIDs))
			if err := a.saveTaskOutputToFile(c, task, target); err != nil {
				return err
			}
			savedFiles = append(savedFiles, target)
		}
		delete(task, "imageDataUrl")
		finished = append(finished, task)
		if st := strVal(task, "status"); st != "succeeded" {
			failedErr = fmt.Sprintf("任务 %s 状态为 %s：%s", id, st, strVal(task, "error"))
		}
	}

	payload := map[string]any{"tasks": finished}
	if len(finished) == 1 {
		payload["task"] = finished[0]
	}
	if len(savedFiles) > 0 {
		payload["savedTo"] = savedFiles
	}
	if opts.jsonOut {
		a.emitJSON(map[string]any{"ok": failedErr == "", "data": payload, "error": failedErr})
	} else {
		var b strings.Builder
		for _, t := range finished {
			fmt.Fprintf(&b, "%s | %s | saved=%s", strVal(t, "id"), strVal(t, "status"), strVal(t, "savedPath"))
			if errMsg := strVal(t, "error"); errMsg != "" {
				fmt.Fprintf(&b, " | error=%s", errMsg)
			}
			b.WriteString("\n")
		}
		if len(savedFiles) > 0 {
			fmt.Fprintf(&b, "已下载到本地：%s\n", strings.Join(savedFiles, ", "))
		}
		a.writeText(a.out, b.String())
	}
	if failedErr != "" {
		return fmt.Errorf("%s", failedErr)
	}
	return nil
}

func indexedSavePath(base string, idx, total int) string {
	if total <= 1 {
		return base
	}
	ext := filepath.Ext(base)
	stem := strings.TrimSuffix(base, ext)
	return fmt.Sprintf("%s-%d%s", stem, idx+1, ext)
}

func (a *App) saveTaskOutputToFile(c *client.Client, task map[string]any, target string) error {
	if dataURL := strVal(task, "imageDataUrl"); dataURL != "" {
		return client.WriteDataURLToFile(dataURL, target)
	}
	savedPath := strVal(task, "savedPath")
	if savedPath == "" {
		return fmt.Errorf("任务 %s 未产出可下载的图片", strVal(task, "id"))
	}
	env, err := c.DoJSON(context.Background(), http.MethodGet, "/api/v1/outputs/content?path="+url.QueryEscape(savedPath), nil)
	if err != nil {
		return err
	}
	return client.WriteDataURLToFile(strVal(decodeRawMap(env.Data), "dataUrl"), target)
}

// ==================== Task & History ====================

func (a *App) cmdTask(opts globalOpts, sub []string) error {
	action, args, err := requireSubcommand("task", sub)
	if err != nil {
		return err
	}
	switch action {
	case "list":
		f, err := parseCommandFlags(args, flagSpec{})
		if err != nil {
			return err
		}
		path := "/api/v1/tasks"
		if f.has("limit") {
			n, err := parsePositiveInt(f.str("limit"), "--limit")
			if err != nil {
				return err
			}
			path += "?limit=" + strconv.Itoa(n)
		}
		env, err := a.callJSON(opts, http.MethodGet, path, nil)
		if err != nil {
			return err
		}
		return a.printEnvelope(opts.jsonOut, env, renderTaskListSummary)
	case "get":
		f, err := parseCommandFlags(args, flagSpec{boolFlags: map[string]bool{"include-image": true}})
		if err != nil {
			return err
		}
		if len(f.positionals) < 1 {
			return usagef("task get 需要指定任务 ID")
		}
		path := "/api/v1/tasks/" + url.PathEscape(f.positionals[0])
		if f.flag("include-image") {
			path += "?includeImage=true"
		}
		env, err := a.callJSON(opts, http.MethodGet, path, nil)
		if err != nil {
			return err
		}
		return a.printEnvelope(opts.jsonOut, env, renderSingleTaskSummary)
	case "wait":
		f, err := parseCommandFlags(args, flagSpec{})
		if err != nil {
			return err
		}
		if len(f.positionals) < 1 {
			return usagef("task wait 需要指定任务 ID")
		}
		return a.waitAndPresentTasks(opts, []string{f.positionals[0]}, f.str("wait-timeout"), f.str("save-to"))
	case "cancel":
		f, err := parseCommandFlags(args, flagSpec{})
		if err != nil {
			return err
		}
		if len(f.positionals) < 1 {
			return usagef("task cancel 需要指定任务 ID")
		}
		env, err := a.callJSON(opts, http.MethodPost, "/api/v1/tasks/"+url.PathEscape(f.positionals[0])+"/cancel", map[string]any{})
		if err != nil {
			return err
		}
		return a.printEnvelope(opts.jsonOut, env, func(m map[string]any) string {
			return fmt.Sprintf("已请求取消任务：%s", strVal(m, "taskId"))
		})
	default:
		return usagef("未知 task 子命令: %s", action)
	}
}

func (a *App) cmdHistory(opts globalOpts, sub []string) error {
	action, args, err := requireSubcommand("history", sub)
	if err != nil {
		return err
	}
	switch action {
	case "list":
		f, err := parseCommandFlags(args, flagSpec{})
		if err != nil {
			return err
		}
		qs := url.Values{}
		if f.has("limit") {
			qs.Set("limit", f.str("limit"))
		}
		if f.has("status") {
			qs.Set("status", f.str("status"))
		}
		if f.has("mode") {
			qs.Set("mode", f.str("mode"))
		}
		path := "/api/v1/task-history"
		if encoded := qs.Encode(); encoded != "" {
			path += "?" + encoded
		}
		env, err := a.callJSON(opts, http.MethodGet, path, nil)
		if err != nil {
			return err
		}
		return a.printEnvelope(opts.jsonOut, env, func(m map[string]any) string {
			items := sliceVal(m, "items")
			if len(items) == 0 {
				return "暂无生图任务历史"
			}
			var b strings.Builder
			for _, raw := range items {
				it, _ := raw.(map[string]any)
				fmt.Fprintf(&b, "%s | %s | %s | %s | %s\n",
					strVal(it, "taskId"), strVal(it, "mode"), strVal(it, "status"),
					strVal(it, "model"), strings.ReplaceAll(strVal(it, "prompt"), "\n", " "))
			}
			return b.String()
		})
	case "delete":
		f, err := parseCommandFlags(args, flagSpec{
			boolFlags:  map[string]bool{"force": true},
			shortAlias: map[string]string{"f": "force"},
		})
		if err != nil {
			return err
		}
		if len(f.positionals) == 0 {
			return usagef("history delete 需要至少一个历史 ID 或任务 ID")
		}
		body := map[string]any{"ids": f.positionals, "expectedVersion": f.str("expected-version"), "force": f.flag("force")}
		env, err := a.callJSON(opts, http.MethodDelete, "/api/v1/task-history", body)
		if err != nil {
			return err
		}
		return a.printEnvelope(opts.jsonOut, env, func(m map[string]any) string {
			return fmt.Sprintf("已删除历史记录，剩余 %d 条", intVal(m, "remaining"))
		})
	case "clear":
		f, err := parseCommandFlags(args, flagSpec{
			boolFlags:  map[string]bool{"force": true, "dry-run": true},
			shortAlias: map[string]string{"f": "force"},
		})
		if err != nil {
			return err
		}
		body := map[string]any{"clear": true, "expectedVersion": f.str("expected-version"), "force": f.flag("force")}
		if f.flag("dry-run") {
			return a.emitDryRun(opts.jsonOut, "DELETE /api/v1/task-history", body)
		}
		env, err := a.callJSON(opts, http.MethodDelete, "/api/v1/task-history", body)
		if err != nil {
			return err
		}
		return a.printEnvelope(opts.jsonOut, env, func(_ map[string]any) string { return "已清空生图任务历史" })
	default:
		return usagef("未知 history 子命令: %s", action)
	}
}

func (a *App) emitDryRun(jsonOut bool, endpoint string, body any) error {
	if jsonOut {
		a.emitJSON(map[string]any{"ok": true, "dryRun": true, "endpoint": endpoint, "payload": body})
		return nil
	}
	a.writeText(a.out, fmt.Sprintf("[dry-run] 预演目标：%s（未真正提交）\n", endpoint))
	return nil
}

func renderTaskListSummary(m map[string]any) string {
	tasks := sliceVal(m, "tasks")
	if len(tasks) == 0 {
		return "暂无生图任务"
	}
	var b strings.Builder
	for _, raw := range tasks {
		t, _ := raw.(map[string]any)
		fmt.Fprintf(&b, "%s | %s | %s | saved=%s | %s\n",
			strVal(t, "id"), strVal(t, "mode"), strVal(t, "status"), strVal(t, "savedPath"), strVal(t, "prompt"))
	}
	return b.String()
}

func renderSingleTaskSummary(m map[string]any) string {
	t := mapVal(m, "task")
	return fmt.Sprintf("任务: %s\n模式: %s\n状态: %s\n输出: %s\n提示词: %s\n错误: %s",
		strVal(t, "id"), strVal(t, "mode"), strVal(t, "status"),
		strVal(t, "savedPath"), strVal(t, "prompt"), strVal(t, "error"))
}
