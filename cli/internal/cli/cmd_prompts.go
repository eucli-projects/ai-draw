package cli

import (
	"fmt"
	"net/http"
	"net/url"
	"strings"
)

func (a *App) cmdPromptFolder(opts globalOpts, sub []string) error {
	action, args, err := requireSubcommand("prompt-folder", sub)
	if err != nil {
		return err
	}
	switch action {
	case "list":
		return a.cmdPromptFolderList(opts)
	case "add":
		return a.cmdPromptFolderAdd(opts, args)
	case "rename":
		return a.cmdPromptFolderRename(opts, args)
	case "use":
		return a.cmdPromptFolderUse(opts, args)
	case "delete":
		return a.cmdPromptFolderDelete(opts, args)
	default:
		return usagef("未知 prompt-folder 子命令: %s", action)
	}
}

func (a *App) cmdPromptFolderList(opts globalOpts) error {
	env, err := a.callJSON(opts, http.MethodGet, "/api/v1/prompt-library", nil)
	if err != nil {
		return err
	}
	return a.printEnvelope(opts.jsonOut, env, func(m map[string]any) string {
		activeID := strVal(m, "activeFolderId")
		var b strings.Builder
		for _, raw := range sliceVal(m, "folders") {
			item, _ := raw.(map[string]any)
			mark := " "
			if strVal(item, "id") == activeID {
				mark = "*"
			}
			fmt.Fprintf(&b, "%s %s | %s (%d 条)\n", mark, strVal(item, "id"), strVal(item, "name"), len(sliceVal(item, "prompts")))
		}
		return b.String()
	})
}

func (a *App) cmdPromptFolderAdd(opts globalOpts, args []string) error {
	f, err := parseCommandFlags(args, flagSpec{boolFlags: map[string]bool{"set-active": true}})
	if err != nil {
		return err
	}
	name := f.str("name")
	if name == "" && len(f.positionals) > 0 {
		name = f.positionals[0]
	}
	if name == "" {
		return usagef("prompt-folder add 需要 --name <名称>")
	}
	body := map[string]any{"name": name, "setActive": f.flag("set-active"), "expectedVersion": f.str("expected-version")}
	env, err := a.callJSON(opts, http.MethodPost, "/api/v1/prompt-library/folders", body)
	if err != nil {
		return err
	}
	return a.printEnvelope(opts.jsonOut, env, func(m map[string]any) string {
		return fmt.Sprintf("已新建提示词收藏夹：%s（%s）", strVal(m, "id"), strVal(m, "name"))
	})
}

func (a *App) cmdPromptFolderRename(opts globalOpts, args []string) error {
	f, err := parseCommandFlags(args, flagSpec{})
	if err != nil {
		return err
	}
	if len(f.positionals) < 1 || !f.has("name") {
		return usagef("prompt-folder rename 需要 <文件夹ID|名称> --name <新名称>")
	}
	body := map[string]any{"name": f.str("name"), "expectedVersion": f.str("expected-version")}
	env, err := a.callJSON(opts, http.MethodPatch, "/api/v1/prompt-library/folders/"+url.PathEscape(f.positionals[0]), body)
	if err != nil {
		return err
	}
	return a.printEnvelope(opts.jsonOut, env, func(m map[string]any) string {
		return fmt.Sprintf("已重命名提示词收藏夹：%s -> %s", strVal(m, "id"), strVal(m, "name"))
	})
}

func (a *App) cmdPromptFolderUse(opts globalOpts, args []string) error {
	f, err := parseCommandFlags(args, flagSpec{})
	if err != nil {
		return err
	}
	if len(f.positionals) < 1 {
		return usagef("prompt-folder use 需要指定文件夹 ID 或名称")
	}
	env, err := a.callJSON(opts, http.MethodPost, "/api/v1/prompt-library/folders/"+url.PathEscape(f.positionals[0])+"/activate", map[string]any{})
	if err != nil {
		return err
	}
	return a.printEnvelope(opts.jsonOut, env, func(m map[string]any) string {
		return fmt.Sprintf("已切换当前提示词收藏夹：%s（%s）", strVal(m, "id"), strVal(m, "name"))
	})
}

func (a *App) cmdPromptFolderDelete(opts globalOpts, args []string) error {
	f, err := parseCommandFlags(args, flagSpec{
		boolFlags:  map[string]bool{"force": true, "dry-run": true},
		shortAlias: map[string]string{"f": "force"},
	})
	if err != nil {
		return err
	}
	if len(f.positionals) < 1 {
		return usagef("prompt-folder delete 需要指定文件夹 ID 或名称")
	}
	body := map[string]any{"expectedVersion": f.str("expected-version"), "force": f.flag("force")}
	if f.flag("dry-run") {
		return a.emitDryRun(opts.jsonOut, "DELETE /api/v1/prompt-library/folders/"+f.positionals[0], body)
	}
	env, err := a.callJSON(opts, http.MethodDelete, "/api/v1/prompt-library/folders/"+url.PathEscape(f.positionals[0]), body)
	if err != nil {
		return err
	}
	return a.printEnvelope(opts.jsonOut, env, func(m map[string]any) string {
		return fmt.Sprintf("已删除提示词收藏夹：%s", strVal(m, "deletedId"))
	})
}

func (a *App) cmdPrompt(opts globalOpts, sub []string) error {
	action, args, err := requireSubcommand("prompt", sub)
	if err != nil {
		return err
	}
	switch action {
	case "list":
		return a.cmdPromptListOrSearch(opts, args, false)
	case "search":
		return a.cmdPromptListOrSearch(opts, args, true)
	case "add":
		return a.cmdPromptAdd(opts, args)
	case "update":
		return a.cmdPromptUpdate(opts, args)
	case "move":
		return a.cmdPromptMove(opts, args)
	case "delete":
		return a.cmdPromptDelete(opts, args)
	default:
		return usagef("未知 prompt 子命令: %s", action)
	}
}

func (a *App) cmdPromptListOrSearch(opts globalOpts, args []string, requireQuery bool) error {
	f, err := parseCommandFlags(args, flagSpec{})
	if err != nil {
		return err
	}
	q := f.str("q")
	if q == "" && len(f.positionals) > 0 {
		q = f.positionals[0]
	}
	if requireQuery && strings.TrimSpace(q) == "" {
		return usagef("prompt search 需要关键词")
	}
	qs := url.Values{}
	if q != "" {
		qs.Set("q", q)
	}
	if f.has("folder") {
		qs.Set("folder", f.str("folder"))
	}
	path := "/api/v1/prompt-library/search"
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
			return "暂无匹配的提示词"
		}
		var b strings.Builder
		for _, raw := range items {
			item, _ := raw.(map[string]any)
			fmt.Fprintf(&b, "%s [%s] %s\n", strVal(item, "id"), strVal(item, "folderName"), strings.ReplaceAll(strVal(item, "text"), "\n", " "))
		}
		return b.String()
	})
}

func (a *App) cmdPromptAdd(opts globalOpts, args []string) error {
	f, err := parseCommandFlags(args, flagSpec{})
	if err != nil {
		return err
	}
	direct := f.str("text")
	if direct == "" && len(f.positionals) > 0 {
		direct = f.positionals[0]
	}
	text, err := a.resolveTextInput(direct, f.str("text-file"), "提示词正文（--text 或 --text-file）", true)
	if err != nil {
		return err
	}
	body := map[string]any{
		"folderId":        f.str("folder"),
		"text":            text,
		"expectedVersion": f.str("expected-version"),
	}
	env, err := a.callJSON(opts, http.MethodPost, "/api/v1/prompt-library/prompts", body)
	if err != nil {
		return err
	}
	return a.printEnvelope(opts.jsonOut, env, func(m map[string]any) string {
		return fmt.Sprintf("已收藏提示词：%s（文件夹=%s）", strVal(m, "id"), strVal(m, "folderId"))
	})
}

func (a *App) cmdPromptUpdate(opts globalOpts, args []string) error {
	f, err := parseCommandFlags(args, flagSpec{})
	if err != nil {
		return err
	}
	if len(f.positionals) < 1 {
		return usagef("prompt update 需要指定提示词 ID")
	}
	text, err := a.resolveTextInput(f.str("text"), f.str("text-file"), "提示词正文（--text 或 --text-file）", true)
	if err != nil {
		return err
	}
	body := map[string]any{"text": text, "expectedVersion": f.str("expected-version")}
	env, err := a.callJSON(opts, http.MethodPatch, "/api/v1/prompt-library/prompts/"+url.PathEscape(f.positionals[0]), body)
	if err != nil {
		return err
	}
	return a.printEnvelope(opts.jsonOut, env, func(m map[string]any) string {
		return fmt.Sprintf("已更新提示词：%s", strVal(m, "id"))
	})
}

func (a *App) cmdPromptMove(opts globalOpts, args []string) error {
	f, err := parseCommandFlags(args, flagSpec{})
	if err != nil {
		return err
	}
	if len(f.positionals) < 1 || !f.has("to") {
		return usagef("prompt move 需要 <提示词ID> --to <目标文件夹ID|名称>")
	}
	body := map[string]any{"targetFolderId": f.str("to"), "expectedVersion": f.str("expected-version")}
	env, err := a.callJSON(opts, http.MethodPatch, "/api/v1/prompt-library/prompts/"+url.PathEscape(f.positionals[0]), body)
	if err != nil {
		return err
	}
	return a.printEnvelope(opts.jsonOut, env, func(m map[string]any) string {
		return fmt.Sprintf("已移动提示词 %s 到文件夹 %s", strVal(m, "id"), strVal(m, "folderId"))
	})
}

func (a *App) cmdPromptDelete(opts globalOpts, args []string) error {
	f, err := parseCommandFlags(args, flagSpec{
		boolFlags:  map[string]bool{"force": true, "dry-run": true},
		shortAlias: map[string]string{"f": "force"},
	})
	if err != nil {
		return err
	}
	if len(f.positionals) < 1 {
		return usagef("prompt delete 需要指定提示词 ID")
	}
	body := map[string]any{"expectedVersion": f.str("expected-version"), "force": f.flag("force")}
	if f.flag("dry-run") {
		return a.emitDryRun(opts.jsonOut, "DELETE /api/v1/prompt-library/prompts/"+f.positionals[0], body)
	}
	env, err := a.callJSON(opts, http.MethodDelete, "/api/v1/prompt-library/prompts/"+url.PathEscape(f.positionals[0]), body)
	if err != nil {
		return err
	}
	return a.printEnvelope(opts.jsonOut, env, func(m map[string]any) string {
		return fmt.Sprintf("已删除提示词：%s", strVal(m, "deletedId"))
	})
}

func (a *App) cmdPromptHistory(opts globalOpts, sub []string) error {
	action, args, err := requireSubcommand("prompt-history", sub)
	if err != nil {
		return err
	}
	switch action {
	case "list":
		env, err := a.callJSON(opts, http.MethodGet, "/api/v1/prompt-history", nil)
		if err != nil {
			return err
		}
		return a.printEnvelope(opts.jsonOut, env, func(m map[string]any) string {
			items := sliceVal(m, "items")
			if len(items) == 0 {
				return "暂无提示词历史"
			}
			var b strings.Builder
			for i, raw := range items {
				fmt.Fprintf(&b, "%d. %s\n", i+1, fmt.Sprint(raw))
			}
			return b.String()
		})
	case "add":
		f, err := parseCommandFlags(args, flagSpec{})
		if err != nil {
			return err
		}
		direct := f.str("text")
		if direct == "" && len(f.positionals) > 0 {
			direct = f.positionals[0]
		}
		text, err := a.resolveTextInput(direct, f.str("text-file"), "提示词内容", true)
		if err != nil {
			return err
		}
		env, err := a.callJSON(opts, http.MethodPost, "/api/v1/prompt-history", map[string]any{"text": text})
		if err != nil {
			return err
		}
		return a.printEnvelope(opts.jsonOut, env, func(_ map[string]any) string { return "已记录提示词历史" })
	case "delete":
		f, err := parseCommandFlags(args, flagSpec{
			boolFlags:  map[string]bool{"force": true},
			shortAlias: map[string]string{"f": "force"},
		})
		if err != nil {
			return err
		}
		if len(f.positionals) == 0 {
			return usagef("prompt-history delete 需要至少一条提示词正文")
		}
		body := map[string]any{"texts": f.positionals, "expectedVersion": f.str("expected-version"), "force": f.flag("force")}
		env, err := a.callJSON(opts, http.MethodDelete, "/api/v1/prompt-history", body)
		if err != nil {
			return err
		}
		return a.printEnvelope(opts.jsonOut, env, func(m map[string]any) string {
			return fmt.Sprintf("已删除提示词历史，剩余 %d 条", intVal(m, "count"))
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
			return a.emitDryRun(opts.jsonOut, "DELETE /api/v1/prompt-history", body)
		}
		env, err := a.callJSON(opts, http.MethodDelete, "/api/v1/prompt-history", body)
		if err != nil {
			return err
		}
		return a.printEnvelope(opts.jsonOut, env, func(_ map[string]any) string { return "已清空提示词历史" })
	default:
		return usagef("未知 prompt-history 子命令: %s", action)
	}
}
