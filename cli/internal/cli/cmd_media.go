package cli

import (
	"fmt"
	"net/http"
	"net/url"
	"strings"

	"fast-window-ai-draw-cli/internal/client"
)

func (a *App) cmdRef(opts globalOpts, sub []string) error {
	action, args, err := requireSubcommand("ref", sub)
	if err != nil {
		return err
	}
	switch action {
	case "list":
		return a.cmdRefList(opts, args)
	case "import":
		return a.cmdRefImport(opts, args)
	case "export":
		return a.cmdRefExport(opts, args)
	case "save-to":
		return a.cmdRefSaveTo(opts, args)
	case "delete":
		return a.cmdRefDelete(opts, args)
	default:
		return usagef("未知 ref 子命令: %s", action)
	}
}

func (a *App) cmdRefList(opts globalOpts, args []string) error {
	f, err := parseCommandFlags(args, flagSpec{})
	if err != nil {
		return err
	}
	qs := url.Values{}
	if f.has("folder") {
		qs.Set("folder", f.str("folder"))
	}
	if f.has("q") {
		qs.Set("q", f.str("q"))
	}
	path := "/api/v1/ref-library"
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
			return "暂无参考图"
		}
		var b strings.Builder
		for _, raw := range items {
			item, _ := raw.(map[string]any)
			fids := sliceVal(item, "folderIds")
			fmt.Fprintf(&b, "%s (folders=%d)\n", strVal(item, "path"), len(fids))
		}
		return b.String()
	})
}

func (a *App) cmdRefImport(opts globalOpts, args []string) error {
	f, err := parseCommandFlags(args, flagSpec{multiFlags: map[string]bool{"folder": true}})
	if err != nil {
		return err
	}
	folders := splitCSVFlags(f.list("folder"))
	if f.has("from-output") {
		body := map[string]any{"fromOutputPath": f.str("from-output"), "folderIds": folders}
		env, err := a.callJSON(opts, http.MethodPost, "/api/v1/ref-library/import", body)
		if err != nil {
			return err
		}
		return a.printEnvelope(opts.jsonOut, env, func(m map[string]any) string {
			return fmt.Sprintf("已导入参考图：%s", strVal(m, "savedPath"))
		})
	}
	if len(f.positionals) == 0 {
		return usagef("ref import 需要至少一个本地图片路径或 --from-output <出图路径>")
	}
	if len(f.positionals) == 1 {
		img, err := client.ReadImageFile(f.positionals[0])
		if err != nil {
			return err
		}
		body := map[string]any{"dataUrlOrBase64": img.DataURL, "folderIds": folders}
		env, err := a.callJSON(opts, http.MethodPost, "/api/v1/ref-library/import", body)
		if err != nil {
			return err
		}
		return a.printEnvelope(opts.jsonOut, env, func(m map[string]any) string {
			return fmt.Sprintf("已导入参考图：%s", strVal(m, "savedPath"))
		})
	}
	saved := make([]string, 0, len(f.positionals))
	for _, localPath := range f.positionals {
		img, err := client.ReadImageFile(localPath)
		if err != nil {
			return err
		}
		env, err := a.callJSON(opts, http.MethodPost, "/api/v1/ref-library/import", map[string]any{
			"dataUrlOrBase64": img.DataURL,
			"folderIds":       folders,
		})
		if err != nil {
			return err
		}
		saved = append(saved, strVal(decodeRawMap(env.Data), "savedPath"))
	}
	if opts.jsonOut {
		a.emitJSON(map[string]any{"ok": true, "data": map[string]any{"savedPaths": saved, "folderIds": folders}})
		return nil
	}
	a.writeText(a.out, fmt.Sprintf("已批量导入 %d 张参考图：%s\n", len(saved), strings.Join(saved, ", ")))
	return nil
}

func (a *App) cmdRefExport(opts globalOpts, args []string) error {
	f, err := parseCommandFlags(args, flagSpec{})
	if err != nil {
		return err
	}
	if len(f.positionals) == 0 || !f.has("target-dir") {
		return usagef("ref export 需要 <参考图路径...> --target-dir <导出目录>")
	}
	body := map[string]any{"paths": f.positionals, "targetDir": f.str("target-dir")}
	env, err := a.callJSON(opts, http.MethodPost, "/api/v1/ref-library/images/export", body)
	if err != nil {
		return err
	}
	return a.printEnvelope(opts.jsonOut, env, func(m map[string]any) string {
		return fmt.Sprintf("已导出 %d 张参考图", len(sliceVal(m, "exportedPaths")))
	})
}

func (a *App) cmdRefSaveTo(opts globalOpts, args []string) error {
	f, err := parseCommandFlags(args, flagSpec{shortAlias: map[string]string{"o": "out"}})
	if err != nil {
		return err
	}
	if len(f.positionals) < 1 || !f.has("out") {
		return usagef("ref save-to 需要 <参考图路径> --out <本地文件路径>")
	}
	env, err := a.callJSON(opts, http.MethodGet, "/api/v1/ref-library/images/content?path="+url.QueryEscape(f.positionals[0]), nil)
	if err != nil {
		return err
	}
	dataURL := strVal(decodeRawMap(env.Data), "dataUrl")
	if err := client.WriteDataURLToFile(dataURL, f.str("out")); err != nil {
		return err
	}
	if opts.jsonOut {
		a.emitJSON(map[string]any{"ok": true, "data": map[string]any{"sourcePath": f.positionals[0], "savedTo": f.str("out")}})
		return nil
	}
	a.writeText(a.out, fmt.Sprintf("已保存到：%s\n", f.str("out")))
	return nil
}

func (a *App) cmdRefDelete(opts globalOpts, args []string) error {
	f, err := parseCommandFlags(args, flagSpec{
		boolFlags:  map[string]bool{"force": true, "dry-run": true},
		shortAlias: map[string]string{"f": "force"},
	})
	if err != nil {
		return err
	}
	if len(f.positionals) == 0 {
		return usagef("ref delete 需要至少一个参考图路径")
	}
	body := map[string]any{"paths": f.positionals, "expectedVersion": f.str("expected-version"), "force": f.flag("force")}
	if f.flag("dry-run") {
		return a.emitDryRun(opts.jsonOut, "DELETE /api/v1/ref-library/images", body)
	}
	env, err := a.callJSON(opts, http.MethodDelete, "/api/v1/ref-library/images", body)
	if err != nil {
		return err
	}
	return a.printEnvelope(opts.jsonOut, env, func(m map[string]any) string {
		return fmt.Sprintf("已删除 %d 张参考图", len(sliceVal(m, "deletedPaths")))
	})
}

// ==================== Reference Folders ====================

func (a *App) cmdRefFolder(opts globalOpts, sub []string) error {
	action, args, err := requireSubcommand("ref-folder", sub)
	if err != nil {
		return err
	}
	switch action {
	case "list":
		return a.cmdRefFolderList(opts)
	case "add":
		return a.cmdRefFolderAdd(opts, args)
	case "rename":
		return a.cmdRefFolderRename(opts, args)
	case "move":
		return a.cmdRefFolderMove(opts, args)
	case "delete":
		return a.cmdRefFolderDelete(opts, args)
	case "assign", "unassign", "set-items":
		return a.cmdRefFolderAssign(opts, action, args)
	case "reorder":
		return a.cmdRefFolderReorder(opts, args)
	default:
		return usagef("未知 ref-folder 子命令: %s", action)
	}
}

func (a *App) cmdRefFolderList(opts globalOpts) error {
	env, err := a.callJSON(opts, http.MethodGet, "/api/v1/ref-library", nil)
	if err != nil {
		return err
	}
	return a.printEnvelope(opts.jsonOut, env, func(m map[string]any) string {
		folders := sliceVal(m, "folders")
		if len(folders) == 0 {
			return "暂无参考图收藏夹"
		}
		var b strings.Builder
		for _, raw := range folders {
			item, _ := raw.(map[string]any)
			fmt.Fprintf(&b, "%s | %s | parent=%s\n", strVal(item, "id"), strVal(item, "name"), strVal(item, "parentId"))
		}
		return b.String()
	})
}

func (a *App) cmdRefFolderAdd(opts globalOpts, args []string) error {
	f, err := parseCommandFlags(args, flagSpec{})
	if err != nil {
		return err
	}
	name := f.str("name")
	if name == "" && len(f.positionals) > 0 {
		name = f.positionals[0]
	}
	if name == "" {
		return usagef("ref-folder add 需要 --name <名称>")
	}
	body := map[string]any{"name": name, "parentId": f.str("parent"), "expectedVersion": f.str("expected-version")}
	env, err := a.callJSON(opts, http.MethodPost, "/api/v1/ref-library/folders", body)
	if err != nil {
		return err
	}
	return a.printEnvelope(opts.jsonOut, env, func(m map[string]any) string {
		return fmt.Sprintf("已新建参考图收藏夹：%s（%s）", strVal(m, "id"), strVal(m, "name"))
	})
}

func (a *App) cmdRefFolderRename(opts globalOpts, args []string) error {
	f, err := parseCommandFlags(args, flagSpec{})
	if err != nil {
		return err
	}
	if len(f.positionals) < 1 || !f.has("name") {
		return usagef("ref-folder rename 需要 <ID|名称> --name <新名称>")
	}
	body := map[string]any{"name": f.str("name"), "expectedVersion": f.str("expected-version")}
	env, err := a.callJSON(opts, http.MethodPatch, "/api/v1/ref-library/folders/"+url.PathEscape(f.positionals[0]), body)
	if err != nil {
		return err
	}
	return a.printEnvelope(opts.jsonOut, env, func(m map[string]any) string {
		return fmt.Sprintf("已重命名参考图收藏夹：%s -> %s", strVal(m, "id"), strVal(m, "name"))
	})
}

func (a *App) cmdRefFolderMove(opts globalOpts, args []string) error {
	f, err := parseCommandFlags(args, flagSpec{})
	if err != nil {
		return err
	}
	if len(f.positionals) < 1 || !f.has("parent") {
		return usagef("ref-folder move 需要 <ID|名称> --parent <父ID|名称|root>")
	}
	parent := strings.TrimSpace(f.str("parent"))
	if strings.EqualFold(parent, "root") {
		parent = ""
	}
	body := map[string]any{"parentId": parent, "expectedVersion": f.str("expected-version")}
	env, err := a.callJSON(opts, http.MethodPatch, "/api/v1/ref-library/folders/"+url.PathEscape(f.positionals[0]), body)
	if err != nil {
		return err
	}
	return a.printEnvelope(opts.jsonOut, env, func(m map[string]any) string {
		return fmt.Sprintf("已移动参考图收藏夹：%s", strVal(m, "id"))
	})
}

func (a *App) cmdRefFolderDelete(opts globalOpts, args []string) error {
	f, err := parseCommandFlags(args, flagSpec{
		boolFlags:  map[string]bool{"force": true, "dry-run": true},
		shortAlias: map[string]string{"f": "force"},
	})
	if err != nil {
		return err
	}
	if len(f.positionals) < 1 {
		return usagef("ref-folder delete 需要指定收藏夹 ID 或名称")
	}
	body := map[string]any{"expectedVersion": f.str("expected-version"), "force": f.flag("force")}
	if f.flag("dry-run") {
		return a.emitDryRun(opts.jsonOut, "DELETE /api/v1/ref-library/folders/"+f.positionals[0], body)
	}
	env, err := a.callJSON(opts, http.MethodDelete, "/api/v1/ref-library/folders/"+url.PathEscape(f.positionals[0]), body)
	if err != nil {
		return err
	}
	return a.printEnvelope(opts.jsonOut, env, func(m map[string]any) string {
		return fmt.Sprintf("已删除参考图收藏夹：%s", strVal(m, "deletedId"))
	})
}

func (a *App) cmdRefFolderReorder(opts globalOpts, args []string) error {
	f, err := parseCommandFlags(args, flagSpec{})
	if err != nil {
		return err
	}
	if len(f.positionals) < 2 {
		return usagef("ref-folder reorder 需要 <收藏夹ID|名称> <参考图路径...>")
	}
	body := map[string]any{"paths": f.positionals[1:], "expectedVersion": f.str("expected-version")}
	env, err := a.callJSON(opts, http.MethodPost, "/api/v1/ref-library/folders/"+url.PathEscape(f.positionals[0])+"/reorder", body)
	if err != nil {
		return err
	}
	return a.printEnvelope(opts.jsonOut, env, func(m map[string]any) string {
		return fmt.Sprintf("已更新收藏夹 %s 排序", strVal(m, "folderId"))
	})
}

func (a *App) cmdRefFolderAssign(opts globalOpts, action string, args []string) error {
	f, err := parseCommandFlags(args, flagSpec{})
	if err != nil {
		return err
	}
	if len(f.positionals) < 2 {
		return usagef("ref-folder %s 需要 <收藏夹ID|名称> <参考图路径...>", action)
	}
	mode := "add"
	switch action {
	case "unassign":
		mode = "remove"
	case "set-items":
		mode = "set"
	}
	body := map[string]any{
		"paths":           f.positionals[1:],
		"mode":            mode,
		"expectedVersion": f.str("expected-version"),
	}
	env, err := a.callJSON(opts, http.MethodPost, "/api/v1/ref-library/folders/"+url.PathEscape(f.positionals[0])+"/assign", body)
	if err != nil {
		return err
	}
	return a.printEnvelope(opts.jsonOut, env, func(m map[string]any) string {
		return fmt.Sprintf("已更新参考图收藏夹 %s（mode=%s，共 %d 张）", strVal(m, "folderId"), mode, len(f.positionals[1:]))
	})
}

// ==================== Output Gallery ====================

func (a *App) cmdOutput(opts globalOpts, sub []string) error {
	action, args, err := requireSubcommand("output", sub)
	if err != nil {
		return err
	}
	switch action {
	case "dir":
		env, err := a.callJSON(opts, http.MethodGet, "/api/v1/outputs/dir", nil)
		if err != nil {
			return err
		}
		return a.printEnvelope(opts.jsonOut, env, func(m map[string]any) string { return strVal(m, "outputDir") })
	case "set-dir":
		f, err := parseCommandFlags(args, flagSpec{})
		if err != nil {
			return err
		}
		if len(f.positionals) < 1 {
			return usagef("output set-dir 需要绝对目录路径")
		}
		env, err := a.callJSON(opts, http.MethodPut, "/api/v1/outputs/dir", map[string]any{"outputDir": f.positionals[0]})
		if err != nil {
			return err
		}
		return a.printEnvelope(opts.jsonOut, env, func(m map[string]any) string {
			return fmt.Sprintf("已切换输出目录：%s", strVal(m, "outputDir"))
		})
	case "list":
		env, err := a.callJSON(opts, http.MethodGet, "/api/v1/outputs", nil)
		if err != nil {
			return err
		}
		return a.printEnvelope(opts.jsonOut, env, func(m map[string]any) string {
			paths := sliceVal(m, "paths")
			if len(paths) == 0 {
				return fmt.Sprintf("输出目录为空（%s）", strVal(m, "outputDir"))
			}
			var b strings.Builder
			fmt.Fprintf(&b, "输出目录: %s（共 %d 张）\n", strVal(m, "outputDir"), len(paths))
			for _, p := range paths {
				fmt.Fprintf(&b, "  %s\n", fmt.Sprint(p))
			}
			return b.String()
		})
	case "import":
		return a.cmdOutputImport(opts, args)
	case "export":
		return a.cmdOutputExport(opts, args)
	case "save-to":
		return a.cmdOutputSaveTo(opts, args)
	case "to-ref":
		return a.cmdOutputToRef(opts, args)
	case "delete":
		return a.cmdOutputDelete(opts, args)
	default:
		return usagef("未知 output 子命令: %s", action)
	}
}

func (a *App) cmdOutputImport(opts globalOpts, args []string) error {
	f, err := parseCommandFlags(args, flagSpec{})
	if err != nil {
		return err
	}
	if len(f.positionals) == 0 {
		return usagef("output import 需要至少一个本地图片路径")
	}
	saved := make([]string, 0, len(f.positionals))
	for _, localPath := range f.positionals {
		img, err := client.ReadImageFile(localPath)
		if err != nil {
			return err
		}
		env, err := a.callJSON(opts, http.MethodPost, "/api/v1/outputs/import", map[string]any{"dataUrlOrBase64": img.DataURL})
		if err != nil {
			return err
		}
		saved = append(saved, strVal(decodeRawMap(env.Data), "savedPath"))
	}
	if opts.jsonOut {
		a.emitJSON(map[string]any{"ok": true, "data": map[string]any{"savedPaths": saved}})
		return nil
	}
	a.writeText(a.out, fmt.Sprintf("已导入 %d 张图片到输出目录：%s\n", len(saved), strings.Join(saved, ", ")))
	return nil
}

func (a *App) cmdOutputExport(opts globalOpts, args []string) error {
	f, err := parseCommandFlags(args, flagSpec{})
	if err != nil {
		return err
	}
	if len(f.positionals) == 0 || !f.has("target-dir") {
		return usagef("output export 需要 <出图路径...> --target-dir <导出目录>")
	}
	env, err := a.callJSON(opts, http.MethodPost, "/api/v1/outputs/export", map[string]any{
		"paths":     f.positionals,
		"targetDir": f.str("target-dir"),
	})
	if err != nil {
		return err
	}
	return a.printEnvelope(opts.jsonOut, env, func(m map[string]any) string {
		return fmt.Sprintf("已导出 %d 张出图", len(sliceVal(m, "exportedPaths")))
	})
}

func (a *App) cmdOutputSaveTo(opts globalOpts, args []string) error {
	f, err := parseCommandFlags(args, flagSpec{shortAlias: map[string]string{"o": "out"}})
	if err != nil {
		return err
	}
	if len(f.positionals) < 1 || !f.has("out") {
		return usagef("output save-to 需要 <出图路径> --out <本地文件路径>")
	}
	env, err := a.callJSON(opts, http.MethodGet, "/api/v1/outputs/content?path="+url.QueryEscape(f.positionals[0]), nil)
	if err != nil {
		return err
	}
	if err := client.WriteDataURLToFile(strVal(decodeRawMap(env.Data), "dataUrl"), f.str("out")); err != nil {
		return err
	}
	if opts.jsonOut {
		a.emitJSON(map[string]any{"ok": true, "data": map[string]any{"sourcePath": f.positionals[0], "savedTo": f.str("out")}})
		return nil
	}
	a.writeText(a.out, fmt.Sprintf("已保存到：%s\n", f.str("out")))
	return nil
}

func (a *App) cmdOutputToRef(opts globalOpts, args []string) error {
	f, err := parseCommandFlags(args, flagSpec{multiFlags: map[string]bool{"folder": true}})
	if err != nil {
		return err
	}
	if len(f.positionals) == 0 {
		return usagef("output to-ref 需要至少一个出图路径")
	}
	body := map[string]any{"paths": f.positionals, "folderIds": splitCSVFlags(f.list("folder"))}
	env, err := a.callJSON(opts, http.MethodPost, "/api/v1/outputs/to-ref", body)
	if err != nil {
		return err
	}
	return a.printEnvelope(opts.jsonOut, env, func(m map[string]any) string {
		return fmt.Sprintf("已收藏 %d 张出图到参考图库", len(sliceVal(m, "savedPaths")))
	})
}

func (a *App) cmdOutputDelete(opts globalOpts, args []string) error {
	f, err := parseCommandFlags(args, flagSpec{
		boolFlags:  map[string]bool{"force": true, "dry-run": true},
		shortAlias: map[string]string{"f": "force"},
	})
	if err != nil {
		return err
	}
	if len(f.positionals) == 0 {
		return usagef("output delete 需要至少一个出图路径")
	}
	body := map[string]any{"paths": f.positionals, "expectedVersion": f.str("expected-version"), "force": f.flag("force")}
	if f.flag("dry-run") {
		return a.emitDryRun(opts.jsonOut, "DELETE /api/v1/outputs", body)
	}
	env, err := a.callJSON(opts, http.MethodDelete, "/api/v1/outputs", body)
	if err != nil {
		return err
	}
	return a.printEnvelope(opts.jsonOut, env, func(m map[string]any) string {
		return fmt.Sprintf("已删除 %d 张出图", len(sliceVal(m, "deletedPaths")))
	})
}
