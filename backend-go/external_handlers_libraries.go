package main

import (
	"net/http"
	"strings"
)

// ==================== ComfyUI Workflows ====================

func (svc *service) handleExtWorkflows(w http.ResponseWriter, r *http.Request, segs []string) {
	switch len(segs) {
	case 1:
		if r.Method != http.MethodGet {
			writeExtMethodNotAllowed(w, http.MethodGet)
			return
		}
		svc.extListWorkflows(w, r)
	case 2:
		if segs[1] == "import" {
			if r.Method != http.MethodPost {
				writeExtMethodNotAllowed(w, http.MethodPost)
				return
			}
			svc.extImportWorkflow(w, r)
			return
		}
		switch r.Method {
		case http.MethodGet:
			svc.extGetWorkflow(w, r, segs[1])
		case http.MethodPatch:
			svc.extPatchWorkflow(w, r, segs[1])
		case http.MethodDelete:
			svc.extDeleteWorkflow(w, r, segs[1])
		default:
			writeExtMethodNotAllowed(w, http.MethodGet, http.MethodPatch, http.MethodDelete)
		}
	case 3:
		if segs[2] == "activate" && r.Method == http.MethodPost {
			svc.extActivateWorkflow(w, r, segs[1])
			return
		}
		writeExtError(w, http.StatusNotFound, errorNotFound, "未知工作流路径")
	default:
		writeExtError(w, http.StatusNotFound, errorNotFound, "未知工作流路径")
	}
}

func findWorkflowIndex(list []comfyWorkflowTemplateDoc, ref string) int {
	target := strings.TrimSpace(ref)
	if target == "" {
		return -1
	}
	for i, w := range list {
		if w.ID == target {
			return i
		}
	}
	for i, w := range list {
		if strings.EqualFold(strings.TrimSpace(w.Name), target) {
			return i
		}
	}
	return -1
}

func resolveWorkflowRef(doc comfyWorkflowLibraryDoc, ref string) int {
	if strings.EqualFold(strings.TrimSpace(ref), "active") || strings.TrimSpace(ref) == "" {
		return findWorkflowIndex(doc.Workflows, doc.ActiveWorkflowID)
	}
	return findWorkflowIndex(doc.Workflows, ref)
}

func summarizeWorkflow(tpl comfyWorkflowTemplateDoc, includeRaw bool) map[string]any {
	out := map[string]any{
		"id":          tpl.ID,
		"name":        tpl.Name,
		"description": tpl.Description,
		"nodeCount":   len(tpl.RawWorkflow),
		"paramCount":  len(tpl.Params),
		"params":      tpl.Params,
		"values":      tpl.Values,
		"updatedAt":   tpl.UpdatedAt,
	}
	if includeRaw {
		out["rawWorkflow"] = tpl.RawWorkflow
	}
	return out
}

func (svc *service) extListWorkflows(w http.ResponseWriter, r *http.Request) {
	includeRaw := queryBool(r, "includeRaw")
	svc.dataMu.Lock()
	doc, err := svc.loadComfyWorkflowsDocLocked()
	svc.dataMu.Unlock()
	if err != nil {
		writeExtDirectError(w, err)
		return
	}
	items := make([]map[string]any, 0, len(doc.Workflows))
	for _, wf := range doc.Workflows {
		items = append(items, summarizeWorkflow(wf, includeRaw))
	}
	writeExtOK(w, computeVersion(doc), map[string]any{
		"activeWorkflowId": doc.ActiveWorkflowID,
		"items":            items,
	})
}

func (svc *service) extGetWorkflow(w http.ResponseWriter, _ *http.Request, ref string) {
	svc.dataMu.Lock()
	doc, err := svc.loadComfyWorkflowsDocLocked()
	svc.dataMu.Unlock()
	if err != nil {
		writeExtDirectError(w, err)
		return
	}
	idx := resolveWorkflowRef(doc, ref)
	if idx < 0 {
		writeExtError(w, http.StatusNotFound, errorNotFound, "工作流不存在: "+ref)
		return
	}
	writeExtOK(w, computeVersion(doc), summarizeWorkflow(doc.Workflows[idx], true))
}

func (svc *service) extImportWorkflow(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Name            string         `json:"name"`
		Description     string         `json:"description"`
		RawWorkflow     map[string]any `json:"rawWorkflow"`
		SetActive       bool           `json:"setActive"`
		ExpectedVersion string         `json:"expectedVersion"`
	}
	if !decodeExtBody(w, r, externalAPIMaxJSONBytes, &body) {
		return
	}
	tpl, err := parseComfyAPIWorkflow(body.RawWorkflow, body.Name, body.Description)
	if err != nil {
		writeExtDirectError(w, err)
		return
	}

	svc.dataMu.Lock()
	doc, err := svc.loadComfyWorkflowsDocLocked()
	if err != nil {
		svc.dataMu.Unlock()
		writeExtDirectError(w, err)
		return
	}
	if !checkOptionalExpectedVersion(w, body.ExpectedVersion, computeVersion(doc)) {
		svc.dataMu.Unlock()
		return
	}
	doc.Workflows = append([]comfyWorkflowTemplateDoc{tpl}, doc.Workflows...)
	if body.SetActive || doc.ActiveWorkflowID == "" {
		doc.ActiveWorkflowID = tpl.ID
	}
	if err := svc.saveComfyWorkflowsDocLocked(doc); err != nil {
		svc.dataMu.Unlock()
		writeExtDirectError(w, err)
		return
	}
	ver := computeVersion(normalizeComfyWorkflowLibraryDoc(doc))
	svc.dataMu.Unlock()

	svc.emitStorageChanged("comfyWorkflows")
	writeExtOK(w, ver, summarizeWorkflow(tpl, false))
}

type patchWorkflowBody struct {
	Name            *string               `json:"name"`
	Description     *string               `json:"description"`
	Values          map[string]any        `json:"values"`
	ReplaceValues   bool                  `json:"replaceValues"`
	ParamUpdates    []workflowParamUpdate `json:"paramUpdates"`
	ExpectedVersion string                `json:"expectedVersion"`
	Force           bool                  `json:"force"`
}

type workflowParamUpdate struct {
	Key     string  `json:"key"`
	Label   *string `json:"label"`
	Visible *bool   `json:"visible"`
}

func (svc *service) extPatchWorkflow(w http.ResponseWriter, r *http.Request, ref string) {
	var body patchWorkflowBody
	if !decodeExtBody(w, r, externalAPIMaxJSONBytes, &body) {
		return
	}
	svc.dataMu.Lock()
	doc, err := svc.loadComfyWorkflowsDocLocked()
	if err != nil {
		svc.dataMu.Unlock()
		writeExtDirectError(w, err)
		return
	}
	if !checkOptionalExpectedVersion(w, body.ExpectedVersion, computeVersion(doc)) {
		svc.dataMu.Unlock()
		return
	}
	idx := resolveWorkflowRef(doc, ref)
	if idx < 0 {
		svc.dataMu.Unlock()
		writeExtError(w, http.StatusNotFound, errorNotFound, "工作流不存在: "+ref)
		return
	}
	wf := doc.Workflows[idx]
	applyWorkflowPatch(&wf, body)
	doc.Workflows[idx] = wf
	if err := svc.saveComfyWorkflowsDocLocked(doc); err != nil {
		svc.dataMu.Unlock()
		writeExtDirectError(w, err)
		return
	}
	ver := computeVersion(normalizeComfyWorkflowLibraryDoc(doc))
	svc.dataMu.Unlock()

	svc.emitStorageChanged("comfyWorkflows")
	writeExtOK(w, ver, summarizeWorkflow(wf, false))
}

func applyWorkflowPatch(wf *comfyWorkflowTemplateDoc, body patchWorkflowBody) {
	if body.Name != nil {
		if trimmed := strings.TrimSpace(*body.Name); trimmed != "" {
			wf.Name = trimmed
		}
	}
	if body.Description != nil {
		wf.Description = strings.TrimSpace(*body.Description)
	}
	if body.ReplaceValues {
		wf.Values = map[string]any{}
	}
	for k, v := range body.Values {
		wf.Values[k] = v
	}
	if len(body.ParamUpdates) > 0 {
		updByKey := make(map[string]workflowParamUpdate, len(body.ParamUpdates))
		for _, u := range body.ParamUpdates {
			updByKey[strings.TrimSpace(u.Key)] = u
		}
		for i := range wf.Params {
			u, ok := updByKey[wf.Params[i].Key]
			if !ok {
				continue
			}
			if u.Label != nil && strings.TrimSpace(*u.Label) != "" {
				wf.Params[i].Label = strings.TrimSpace(*u.Label)
			}
			if u.Visible != nil {
				wf.Params[i].Visible = *u.Visible
			}
		}
	}
	wf.UpdatedAt = nowMs()
}

func (svc *service) extActivateWorkflow(w http.ResponseWriter, r *http.Request, ref string) {
	var body struct {
		ExpectedVersion string `json:"expectedVersion"`
	}
	if !decodeExtBody(w, r, externalAPIMaxJSONBytes, &body) {
		return
	}
	svc.dataMu.Lock()
	doc, err := svc.loadComfyWorkflowsDocLocked()
	if err != nil {
		svc.dataMu.Unlock()
		writeExtDirectError(w, err)
		return
	}
	if !checkOptionalExpectedVersion(w, body.ExpectedVersion, computeVersion(doc)) {
		svc.dataMu.Unlock()
		return
	}
	idx := findWorkflowIndex(doc.Workflows, ref)
	if idx < 0 {
		svc.dataMu.Unlock()
		writeExtError(w, http.StatusNotFound, errorNotFound, "工作流不存在: "+ref)
		return
	}
	doc.ActiveWorkflowID = doc.Workflows[idx].ID
	if err := svc.saveComfyWorkflowsDocLocked(doc); err != nil {
		svc.dataMu.Unlock()
		writeExtDirectError(w, err)
		return
	}
	ver := computeVersion(normalizeComfyWorkflowLibraryDoc(doc))
	wf := doc.Workflows[idx]
	svc.dataMu.Unlock()

	svc.emitStorageChanged("comfyWorkflows")
	writeExtOK(w, ver, summarizeWorkflow(wf, false))
}

func (svc *service) extDeleteWorkflow(w http.ResponseWriter, r *http.Request, ref string) {
	var body struct {
		ExpectedVersion string `json:"expectedVersion"`
		Force           bool   `json:"force"`
	}
	if !decodeExtBody(w, r, externalAPIMaxJSONBytes, &body) {
		return
	}
	svc.dataMu.Lock()
	doc, err := svc.loadComfyWorkflowsDocLocked()
	if err != nil {
		svc.dataMu.Unlock()
		writeExtDirectError(w, err)
		return
	}
	if !requireVersionOrForce(w, body.ExpectedVersion, body.Force, computeVersion(doc)) {
		svc.dataMu.Unlock()
		return
	}
	idx := resolveWorkflowRef(doc, ref)
	if idx < 0 {
		svc.dataMu.Unlock()
		writeExtError(w, http.StatusNotFound, errorNotFound, "工作流不存在: "+ref)
		return
	}
	removed := doc.Workflows[idx]
	doc.Workflows = append(doc.Workflows[:idx], doc.Workflows[idx+1:]...)
	if doc.ActiveWorkflowID == removed.ID {
		if len(doc.Workflows) > 0 {
			doc.ActiveWorkflowID = doc.Workflows[0].ID
		} else {
			doc.ActiveWorkflowID = ""
		}
	}
	if err := svc.saveComfyWorkflowsDocLocked(doc); err != nil {
		svc.dataMu.Unlock()
		writeExtDirectError(w, err)
		return
	}
	ver := computeVersion(normalizeComfyWorkflowLibraryDoc(doc))
	activeID := doc.ActiveWorkflowID
	svc.dataMu.Unlock()

	svc.emitStorageChanged("comfyWorkflows")
	writeExtOK(w, ver, map[string]any{"deletedId": removed.ID, "activeWorkflowId": activeID})
}

// ==================== Prompt Library ====================

func (svc *service) handleExtPromptLibrary(w http.ResponseWriter, r *http.Request, segs []string) {
	if len(segs) == 1 {
		if r.Method != http.MethodGet {
			writeExtMethodNotAllowed(w, http.MethodGet)
			return
		}
		svc.dataMu.Lock()
		doc, err := svc.loadPromptLibraryDocLocked()
		svc.dataMu.Unlock()
		if err != nil {
			writeExtDirectError(w, err)
			return
		}
		writeExtOK(w, computeVersion(doc), doc)
		return
	}
	switch segs[1] {
	case "search":
		if r.Method != http.MethodGet {
			writeExtMethodNotAllowed(w, http.MethodGet)
			return
		}
		svc.extSearchPrompts(w, r)
	case "folders":
		svc.handleExtPromptFolders(w, r, segs[2:])
	case "prompts":
		svc.handleExtPrompts(w, r, segs[2:])
	default:
		writeExtError(w, http.StatusNotFound, errorNotFound, "未知提示词库路由")
	}
}

func findPromptFolderIndex(doc promptLibraryDoc, ref string) int {
	target := strings.TrimSpace(ref)
	if target == "" || strings.EqualFold(target, "active") {
		for i, f := range doc.Folders {
			if f.ID == doc.ActiveFolderID {
				return i
			}
		}
		return -1
	}
	for i, f := range doc.Folders {
		if f.ID == target {
			return i
		}
	}
	for i, f := range doc.Folders {
		if strings.EqualFold(strings.TrimSpace(f.Name), target) {
			return i
		}
	}
	return -1
}

func (svc *service) extSearchPrompts(w http.ResponseWriter, r *http.Request) {
	q := strings.ToLower(strings.TrimSpace(r.URL.Query().Get("q")))
	folderFilter := strings.TrimSpace(r.URL.Query().Get("folder"))

	svc.dataMu.Lock()
	doc, err := svc.loadPromptLibraryDocLocked()
	svc.dataMu.Unlock()
	if err != nil {
		writeExtDirectError(w, err)
		return
	}
	items := []map[string]any{}
	for _, f := range doc.Folders {
		if folderFilter != "" && f.ID != folderFilter && !strings.EqualFold(f.Name, folderFilter) {
			continue
		}
		for _, p := range f.Prompts {
			if q != "" && !strings.Contains(strings.ToLower(p.Text), q) {
				continue
			}
			items = append(items, map[string]any{
				"id":         p.ID,
				"text":       p.Text,
				"at":         p.At,
				"folderId":   f.ID,
				"folderName": f.Name,
			})
		}
	}
	writeExtOK(w, computeVersion(doc), map[string]any{"items": items, "total": len(items)})
}

func (svc *service) handleExtPromptFolders(w http.ResponseWriter, r *http.Request, rest []string) {
	switch len(rest) {
	case 0:
		if r.Method != http.MethodPost {
			writeExtMethodNotAllowed(w, http.MethodPost)
			return
		}
		svc.extCreatePromptFolder(w, r)
	case 1:
		switch r.Method {
		case http.MethodPatch:
			svc.extRenamePromptFolder(w, r, rest[0])
		case http.MethodDelete:
			svc.extDeletePromptFolder(w, r, rest[0])
		default:
			writeExtMethodNotAllowed(w, http.MethodPatch, http.MethodDelete)
		}
	case 2:
		if rest[1] == "activate" && r.Method == http.MethodPost {
			svc.extActivatePromptFolder(w, r, rest[0])
			return
		}
		writeExtError(w, http.StatusNotFound, errorNotFound, "未知提示词文件夹操作")
	default:
		writeExtError(w, http.StatusNotFound, errorNotFound, "未知提示词文件夹路径")
	}
}

func (svc *service) extCreatePromptFolder(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Name            string `json:"name"`
		SetActive       bool   `json:"setActive"`
		ExpectedVersion string `json:"expectedVersion"`
	}
	if !decodeExtBody(w, r, externalAPIMaxJSONBytes, &body) {
		return
	}
	name := strings.TrimSpace(body.Name)
	if name == "" {
		writeExtError(w, http.StatusBadRequest, errorBadRequest, "收藏夹名称不能为空")
		return
	}
	folder := promptLibraryFolderDoc{ID: domainID("plf"), Name: name, Prompts: []promptLibraryPromptDoc{}}

	svc.dataMu.Lock()
	doc, err := svc.loadPromptLibraryDocLocked()
	if err != nil {
		svc.dataMu.Unlock()
		writeExtDirectError(w, err)
		return
	}
	if !checkOptionalExpectedVersion(w, body.ExpectedVersion, computeVersion(doc)) {
		svc.dataMu.Unlock()
		return
	}
	doc.Folders = append(doc.Folders, folder)
	if body.SetActive {
		doc.ActiveFolderID = folder.ID
	}
	if err := svc.savePromptLibraryDocLocked(doc); err != nil {
		svc.dataMu.Unlock()
		writeExtDirectError(w, err)
		return
	}
	ver := computeVersion(normalizePromptLibraryDoc(doc))
	svc.dataMu.Unlock()

	svc.emitStorageChanged("promptLibrary")
	writeExtOK(w, ver, folder)
}

func (svc *service) extRenamePromptFolder(w http.ResponseWriter, r *http.Request, ref string) {
	var body struct {
		Name            string `json:"name"`
		ExpectedVersion string `json:"expectedVersion"`
	}
	if !decodeExtBody(w, r, externalAPIMaxJSONBytes, &body) {
		return
	}
	name := strings.TrimSpace(body.Name)
	if name == "" {
		writeExtError(w, http.StatusBadRequest, errorBadRequest, "收藏夹名称不能为空")
		return
	}
	svc.dataMu.Lock()
	doc, err := svc.loadPromptLibraryDocLocked()
	if err != nil {
		svc.dataMu.Unlock()
		writeExtDirectError(w, err)
		return
	}
	if !checkOptionalExpectedVersion(w, body.ExpectedVersion, computeVersion(doc)) {
		svc.dataMu.Unlock()
		return
	}
	idx := findPromptFolderIndex(doc, ref)
	if idx < 0 {
		svc.dataMu.Unlock()
		writeExtError(w, http.StatusNotFound, errorNotFound, "提示词收藏夹不存在: "+ref)
		return
	}
	doc.Folders[idx].Name = name
	if err := svc.savePromptLibraryDocLocked(doc); err != nil {
		svc.dataMu.Unlock()
		writeExtDirectError(w, err)
		return
	}
	ver := computeVersion(normalizePromptLibraryDoc(doc))
	folder := doc.Folders[idx]
	svc.dataMu.Unlock()

	svc.emitStorageChanged("promptLibrary")
	writeExtOK(w, ver, folder)
}

func (svc *service) extActivatePromptFolder(w http.ResponseWriter, r *http.Request, ref string) {
	var body struct {
		ExpectedVersion string `json:"expectedVersion"`
	}
	if !decodeExtBody(w, r, externalAPIMaxJSONBytes, &body) {
		return
	}
	svc.dataMu.Lock()
	doc, err := svc.loadPromptLibraryDocLocked()
	if err != nil {
		svc.dataMu.Unlock()
		writeExtDirectError(w, err)
		return
	}
	if !checkOptionalExpectedVersion(w, body.ExpectedVersion, computeVersion(doc)) {
		svc.dataMu.Unlock()
		return
	}
	idx := findPromptFolderIndex(doc, ref)
	if idx < 0 {
		svc.dataMu.Unlock()
		writeExtError(w, http.StatusNotFound, errorNotFound, "提示词收藏夹不存在: "+ref)
		return
	}
	doc.ActiveFolderID = doc.Folders[idx].ID
	if err := svc.savePromptLibraryDocLocked(doc); err != nil {
		svc.dataMu.Unlock()
		writeExtDirectError(w, err)
		return
	}
	ver := computeVersion(normalizePromptLibraryDoc(doc))
	folder := doc.Folders[idx]
	svc.dataMu.Unlock()

	svc.emitStorageChanged("promptLibrary")
	writeExtOK(w, ver, folder)
}

func (svc *service) extDeletePromptFolder(w http.ResponseWriter, r *http.Request, ref string) {
	var body struct {
		ExpectedVersion string `json:"expectedVersion"`
		Force           bool   `json:"force"`
	}
	if !decodeExtBody(w, r, externalAPIMaxJSONBytes, &body) {
		return
	}
	svc.dataMu.Lock()
	doc, err := svc.loadPromptLibraryDocLocked()
	if err != nil {
		svc.dataMu.Unlock()
		writeExtDirectError(w, err)
		return
	}
	if !requireVersionOrForce(w, body.ExpectedVersion, body.Force, computeVersion(doc)) {
		svc.dataMu.Unlock()
		return
	}
	idx := findPromptFolderIndex(doc, ref)
	if idx < 0 {
		svc.dataMu.Unlock()
		writeExtError(w, http.StatusNotFound, errorNotFound, "提示词收藏夹不存在: "+ref)
		return
	}
	if len(doc.Folders) <= 1 {
		svc.dataMu.Unlock()
		writeExtError(w, http.StatusBadRequest, errorBadRequest, "至少需保留一个提示词收藏夹，无法删除最后一项")
		return
	}
	removed := doc.Folders[idx]
	doc.Folders = append(doc.Folders[:idx], doc.Folders[idx+1:]...)
	if doc.ActiveFolderID == removed.ID {
		doc.ActiveFolderID = doc.Folders[0].ID
	}
	if err := svc.savePromptLibraryDocLocked(doc); err != nil {
		svc.dataMu.Unlock()
		writeExtDirectError(w, err)
		return
	}
	ver := computeVersion(normalizePromptLibraryDoc(doc))
	activeID := doc.ActiveFolderID
	svc.dataMu.Unlock()

	svc.emitStorageChanged("promptLibrary")
	writeExtOK(w, ver, map[string]any{"deletedId": removed.ID, "activeFolderId": activeID})
}

func (svc *service) handleExtPrompts(w http.ResponseWriter, r *http.Request, rest []string) {
	switch len(rest) {
	case 0:
		if r.Method != http.MethodPost {
			writeExtMethodNotAllowed(w, http.MethodPost)
			return
		}
		svc.extAddPrompt(w, r)
	case 1:
		switch r.Method {
		case http.MethodPatch:
			svc.extPatchPrompt(w, r, rest[0])
		case http.MethodDelete:
			svc.extDeletePrompt(w, r, rest[0])
		default:
			writeExtMethodNotAllowed(w, http.MethodPatch, http.MethodDelete)
		}
	default:
		writeExtError(w, http.StatusNotFound, errorNotFound, "未知提示词路径")
	}
}

func (svc *service) extAddPrompt(w http.ResponseWriter, r *http.Request) {
	var body struct {
		FolderID        string `json:"folderId"`
		Text            string `json:"text"`
		ExpectedVersion string `json:"expectedVersion"`
	}
	if !decodeExtBody(w, r, externalAPIMaxJSONBytes, &body) {
		return
	}
	text := strings.TrimSpace(body.Text)
	if text == "" {
		writeExtError(w, http.StatusBadRequest, errorBadRequest, "提示词内容不能为空")
		return
	}
	svc.dataMu.Lock()
	doc, err := svc.loadPromptLibraryDocLocked()
	if err != nil {
		svc.dataMu.Unlock()
		writeExtDirectError(w, err)
		return
	}
	if !checkOptionalExpectedVersion(w, body.ExpectedVersion, computeVersion(doc)) {
		svc.dataMu.Unlock()
		return
	}
	idx := findPromptFolderIndex(doc, body.FolderID)
	if idx < 0 {
		svc.dataMu.Unlock()
		writeExtError(w, http.StatusNotFound, errorNotFound, "提示词收藏夹不存在")
		return
	}
	item := promptLibraryPromptDoc{ID: domainID("plp"), Text: text, At: nowMs()}
	doc.Folders[idx].Prompts = append([]promptLibraryPromptDoc{item}, doc.Folders[idx].Prompts...)
	if err := svc.savePromptLibraryDocLocked(doc); err != nil {
		svc.dataMu.Unlock()
		writeExtDirectError(w, err)
		return
	}
	ver := computeVersion(normalizePromptLibraryDoc(doc))
	folderID := doc.Folders[idx].ID
	svc.dataMu.Unlock()

	svc.emitStorageChanged("promptLibrary")
	writeExtOK(w, ver, map[string]any{"id": item.ID, "text": item.Text, "at": item.At, "folderId": folderID})
}

func findPromptLocation(doc promptLibraryDoc, promptID string) (int, int) {
	for fi, f := range doc.Folders {
		for pi, p := range f.Prompts {
			if p.ID == promptID {
				return fi, pi
			}
		}
	}
	return -1, -1
}

func (svc *service) extPatchPrompt(w http.ResponseWriter, r *http.Request, promptID string) {
	var body struct {
		Text            *string `json:"text"`
		TargetFolderID  *string `json:"targetFolderId"`
		ExpectedVersion string  `json:"expectedVersion"`
		Force           bool    `json:"force"`
	}
	if !decodeExtBody(w, r, externalAPIMaxJSONBytes, &body) {
		return
	}
	svc.dataMu.Lock()
	doc, err := svc.loadPromptLibraryDocLocked()
	if err != nil {
		svc.dataMu.Unlock()
		writeExtDirectError(w, err)
		return
	}
	if !checkOptionalExpectedVersion(w, body.ExpectedVersion, computeVersion(doc)) {
		svc.dataMu.Unlock()
		return
	}
	fi, pi := findPromptLocation(doc, promptID)
	if fi < 0 {
		svc.dataMu.Unlock()
		writeExtError(w, http.StatusNotFound, errorNotFound, "提示词不存在: "+promptID)
		return
	}
	item := doc.Folders[fi].Prompts[pi]
	if body.Text != nil {
		trimmed := strings.TrimSpace(*body.Text)
		if trimmed == "" {
			svc.dataMu.Unlock()
			writeExtError(w, http.StatusBadRequest, errorBadRequest, "提示词内容不能为空")
			return
		}
		item.Text = trimmed
		item.At = nowMs()
	}
	destFolderIdx := fi
	if body.TargetFolderID != nil && strings.TrimSpace(*body.TargetFolderID) != "" {
		dest := findPromptFolderIndex(doc, *body.TargetFolderID)
		if dest < 0 {
			svc.dataMu.Unlock()
			writeExtError(w, http.StatusNotFound, errorNotFound, "目标提示词收藏夹不存在")
			return
		}
		destFolderIdx = dest
	}
	if destFolderIdx == fi {
		doc.Folders[fi].Prompts[pi] = item
	} else {
		doc.Folders[fi].Prompts = append(doc.Folders[fi].Prompts[:pi], doc.Folders[fi].Prompts[pi+1:]...)
		doc.Folders[destFolderIdx].Prompts = append([]promptLibraryPromptDoc{item}, doc.Folders[destFolderIdx].Prompts...)
	}
	if err := svc.savePromptLibraryDocLocked(doc); err != nil {
		svc.dataMu.Unlock()
		writeExtDirectError(w, err)
		return
	}
	ver := computeVersion(normalizePromptLibraryDoc(doc))
	destFolderID := doc.Folders[destFolderIdx].ID
	svc.dataMu.Unlock()

	svc.emitStorageChanged("promptLibrary")
	writeExtOK(w, ver, map[string]any{"id": item.ID, "text": item.Text, "at": item.At, "folderId": destFolderID})
}

func (svc *service) extDeletePrompt(w http.ResponseWriter, r *http.Request, promptID string) {
	var body struct {
		ExpectedVersion string `json:"expectedVersion"`
		Force           bool   `json:"force"`
	}
	if !decodeExtBody(w, r, externalAPIMaxJSONBytes, &body) {
		return
	}
	svc.dataMu.Lock()
	doc, err := svc.loadPromptLibraryDocLocked()
	if err != nil {
		svc.dataMu.Unlock()
		writeExtDirectError(w, err)
		return
	}
	if !requireVersionOrForce(w, body.ExpectedVersion, body.Force, computeVersion(doc)) {
		svc.dataMu.Unlock()
		return
	}
	fi, pi := findPromptLocation(doc, promptID)
	if fi < 0 {
		svc.dataMu.Unlock()
		writeExtError(w, http.StatusNotFound, errorNotFound, "提示词不存在: "+promptID)
		return
	}
	doc.Folders[fi].Prompts = append(doc.Folders[fi].Prompts[:pi], doc.Folders[fi].Prompts[pi+1:]...)
	if err := svc.savePromptLibraryDocLocked(doc); err != nil {
		svc.dataMu.Unlock()
		writeExtDirectError(w, err)
		return
	}
	ver := computeVersion(normalizePromptLibraryDoc(doc))
	svc.dataMu.Unlock()

	svc.emitStorageChanged("promptLibrary")
	writeExtOK(w, ver, map[string]any{"deletedId": promptID})
}

// ==================== Reference Image Library ====================

func (svc *service) handleExtRefLibrary(w http.ResponseWriter, r *http.Request, segs []string) {
	if len(segs) == 1 {
		if r.Method != http.MethodGet {
			writeExtMethodNotAllowed(w, http.MethodGet)
			return
		}
		svc.extListRefLibrary(w, r)
		return
	}
	switch segs[1] {
	case "import":
		if r.Method != http.MethodPost {
			writeExtMethodNotAllowed(w, http.MethodPost)
			return
		}
		svc.extImportRefImage(w, r)
	case "images":
		svc.handleExtRefImages(w, r, segs[2:])
	case "folders":
		svc.handleExtRefFolders(w, r, segs[2:])
	default:
		writeExtError(w, http.StatusNotFound, errorNotFound, "未知参考图库路由")
	}
}

func findRefFolderIndex(doc refLibraryIndexDoc, ref string) int {
	target := strings.TrimSpace(ref)
	if target == "" {
		return -1
	}
	for i, f := range doc.Folders {
		if f.ID == target {
			return i
		}
	}
	for i, f := range doc.Folders {
		if strings.EqualFold(strings.TrimSpace(f.Name), target) {
			return i
		}
	}
	return -1
}

func (svc *service) extListRefLibrary(w http.ResponseWriter, r *http.Request) {
	folderFilter := strings.TrimSpace(r.URL.Query().Get("folder"))
	q := strings.ToLower(strings.TrimSpace(r.URL.Query().Get("q")))

	svc.dataMu.Lock()
	paths, errPaths := svc.referenceImages.list()
	idxDoc, errIdx := svc.loadRefLibraryIndexDocLocked()
	svc.dataMu.Unlock()
	if errPaths != nil {
		writeExtDirectError(w, errPaths)
		return
	}
	if errIdx != nil {
		writeExtDirectError(w, errIdx)
		return
	}

	resolvedFolderID := ""
	if folderFilter != "" && folderFilter != "all" && folderFilter != "unfiled" {
		fi := findRefFolderIndex(idxDoc, folderFilter)
		if fi < 0 {
			writeExtError(w, http.StatusNotFound, errorNotFound, "参考图收藏夹不存在: "+folderFilter)
			return
		}
		resolvedFolderID = idxDoc.Folders[fi].ID
	}

	orderedPaths := orderRefPathsForFolder(paths, idxDoc, resolvedFolderID)
	items := make([]map[string]any, 0, len(orderedPaths))
	for _, p := range orderedPaths {
		fids := idxDoc.FolderIDsByPath[p]
		if !matchesRefFolderFilter(folderFilter, resolvedFolderID, fids) {
			continue
		}
		if q != "" && !strings.Contains(strings.ToLower(p), q) {
			continue
		}
		if fids == nil {
			fids = []string{}
		}
		items = append(items, map[string]any{"path": p, "folderIds": fids})
	}

	writeExtOK(w, computeVersion(idxDoc), map[string]any{
		"folders":    idxDoc.Folders,
		"activeView": idxDoc.ActiveView,
		"items":      items,
		"total":      len(items),
	})
}

func orderRefPathsForFolder(allPaths []string, idxDoc refLibraryIndexDoc, folderID string) []string {
	if folderID == "" {
		return allPaths
	}
	customOrder := idxDoc.FolderItemOrderByFolderID[folderID]
	if len(customOrder) == 0 {
		return allPaths
	}
	available := make(map[string]bool, len(allPaths))
	for _, p := range allPaths {
		available[p] = true
	}
	out := make([]string, 0, len(allPaths))
	seen := map[string]bool{}
	for _, p := range customOrder {
		if available[p] && !seen[p] {
			seen[p] = true
			out = append(out, p)
		}
	}
	for _, p := range allPaths {
		if !seen[p] {
			out = append(out, p)
		}
	}
	return out
}

func matchesRefFolderFilter(rawFilter, resolvedID string, folderIDs []string) bool {
	if rawFilter == "" || rawFilter == "all" {
		return true
	}
	if rawFilter == "unfiled" {
		return len(folderIDs) == 0
	}
	return containsString(folderIDs, resolvedID)
}

func (svc *service) extImportRefImage(w http.ResponseWriter, r *http.Request) {
	var body struct {
		DataURLOrBase64 string   `json:"dataUrlOrBase64"`
		FromOutputPath  string   `json:"fromOutputPath"`
		FolderIDs       []string `json:"folderIds"`
		ExpectedVersion string   `json:"expectedVersion"`
	}
	if !decodeExtBody(w, r, externalAPIMaxUploadBytes, &body) {
		return
	}
	dataStr := strings.TrimSpace(body.DataURLOrBase64)
	if dataStr == "" && strings.TrimSpace(body.FromOutputPath) != "" {
		var err error
		dataStr, err = svc.outputImages.read(body.FromOutputPath)
		if err != nil {
			writeExtDirectError(w, err)
			return
		}
	}
	if dataStr == "" {
		writeExtError(w, http.StatusBadRequest, errorBadRequest, "必须提供 dataUrlOrBase64 或 fromOutputPath")
		return
	}

	svc.dataMu.Lock()
	idxDoc, err := svc.loadRefLibraryIndexDocLocked()
	if err != nil {
		svc.dataMu.Unlock()
		writeExtDirectError(w, err)
		return
	}
	if !checkOptionalExpectedVersion(w, body.ExpectedVersion, computeVersion(idxDoc)) {
		svc.dataMu.Unlock()
		return
	}
	resolvedFolderIDs, err := resolveRefFolderIDList(idxDoc, body.FolderIDs)
	if err != nil {
		svc.dataMu.Unlock()
		writeExtDirectError(w, err)
		return
	}
	savedPath, err := svc.referenceImages.saveBase64(dataStr)
	if err != nil {
		svc.dataMu.Unlock()
		writeExtDirectError(w, err)
		return
	}
	if len(resolvedFolderIDs) > 0 {
		idxDoc.FolderIDsByPath[savedPath] = resolvedFolderIDs
		for _, fid := range resolvedFolderIDs {
			idxDoc.FolderItemOrderByFolderID[fid] = append([]string{savedPath}, removeString(idxDoc.FolderItemOrderByFolderID[fid], savedPath)...)
		}
		if err := svc.saveRefLibraryIndexDocLocked(idxDoc); err != nil {
			svc.dataMu.Unlock()
			writeExtDirectError(w, err)
			return
		}
	}
	ver := computeVersion(normalizeRefLibraryIndexDoc(idxDoc))
	svc.dataMu.Unlock()

	svc.emitStorageChanged("refLibrary")
	writeExtOK(w, ver, map[string]any{"savedPath": savedPath, "folderIds": resolvedFolderIDs})
}

func resolveRefFolderIDList(idxDoc refLibraryIndexDoc, rawRefs []string) ([]string, error) {
	out := make([]string, 0, len(rawRefs))
	seen := map[string]bool{}
	for _, raw := range rawRefs {
		fi := findRefFolderIndex(idxDoc, raw)
		if fi < 0 {
			return nil, newDirectError(errorNotFound, "参考图收藏夹不存在: "+raw)
		}
		fid := idxDoc.Folders[fi].ID
		if !seen[fid] {
			seen[fid] = true
			out = append(out, fid)
		}
	}
	return out, nil
}

func (svc *service) handleExtRefImages(w http.ResponseWriter, r *http.Request, rest []string) {
	if len(rest) == 0 {
		if r.Method != http.MethodDelete {
			writeExtMethodNotAllowed(w, http.MethodDelete)
			return
		}
		svc.extDeleteRefImages(w, r)
		return
	}
	if len(rest) == 1 && rest[0] == "content" {
		if r.Method != http.MethodGet {
			writeExtMethodNotAllowed(w, http.MethodGet)
			return
		}
		rel := strings.TrimSpace(r.URL.Query().Get("path"))
		dataURL, err := svc.referenceImages.read(rel)
		if err != nil {
			writeExtDirectError(w, err)
			return
		}
		writeExtOK(w, "", map[string]any{"path": rel, "dataUrl": dataURL})
		return
	}
	if len(rest) == 1 && rest[0] == "export" {
		if r.Method != http.MethodPost {
			writeExtMethodNotAllowed(w, http.MethodPost)
			return
		}
		var body struct {
			Paths     []string `json:"paths"`
			TargetDir string   `json:"targetDir"`
		}
		if !decodeExtBody(w, r, externalAPIMaxJSONBytes, &body) {
			return
		}
		exported, err := svc.referenceImages.exportToDir(body.Paths, body.TargetDir)
		if err != nil {
			writeExtDirectError(w, err)
			return
		}
		writeExtOK(w, "", map[string]any{"exportedPaths": exported})
		return
	}
	writeExtError(w, http.StatusNotFound, errorNotFound, "未知参考图路径")
}

func (svc *service) extDeleteRefImages(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Paths           []string `json:"paths"`
		ExpectedVersion string   `json:"expectedVersion"`
		Force           bool     `json:"force"`
	}
	if !decodeExtBody(w, r, externalAPIMaxJSONBytes, &body) {
		return
	}
	paths := dedupeStrings(body.Paths, 500)
	if len(paths) == 0 {
		writeExtError(w, http.StatusBadRequest, errorBadRequest, "请指定要删除的参考图 paths")
		return
	}

	svc.dataMu.Lock()
	idxDoc, err := svc.loadRefLibraryIndexDocLocked()
	if err != nil {
		svc.dataMu.Unlock()
		writeExtDirectError(w, err)
		return
	}
	if !requireVersionOrForce(w, body.ExpectedVersion, body.Force, computeVersion(idxDoc)) {
		svc.dataMu.Unlock()
		return
	}
	deleted := make([]string, 0, len(paths))
	for _, p := range paths {
		if err := svc.referenceImages.delete(p); err != nil {
			svc.dataMu.Unlock()
			writeExtDirectError(w, err)
			return
		}
		delete(idxDoc.FolderIDsByPath, p)
		for fid, order := range idxDoc.FolderItemOrderByFolderID {
			idxDoc.FolderItemOrderByFolderID[fid] = removeString(order, p)
		}
		deleted = append(deleted, p)
	}
	if err := svc.saveRefLibraryIndexDocLocked(idxDoc); err != nil {
		svc.dataMu.Unlock()
		writeExtDirectError(w, err)
		return
	}
	ver := computeVersion(normalizeRefLibraryIndexDoc(idxDoc))
	svc.dataMu.Unlock()

	svc.emitStorageChanged("refLibrary")
	writeExtOK(w, ver, map[string]any{"deletedPaths": deleted})
}

func (svc *service) handleExtRefFolders(w http.ResponseWriter, r *http.Request, rest []string) {
	switch len(rest) {
	case 0:
		if r.Method != http.MethodPost {
			writeExtMethodNotAllowed(w, http.MethodPost)
			return
		}
		svc.extCreateRefFolder(w, r)
	case 1:
		switch r.Method {
		case http.MethodPatch:
			svc.extPatchRefFolder(w, r, rest[0])
		case http.MethodDelete:
			svc.extDeleteRefFolder(w, r, rest[0])
		default:
			writeExtMethodNotAllowed(w, http.MethodPatch, http.MethodDelete)
		}
	case 2:
		if r.Method != http.MethodPost {
			writeExtMethodNotAllowed(w, http.MethodPost)
			return
		}
		switch rest[1] {
		case "assign":
			svc.extAssignRefFolder(w, r, rest[0])
		case "reorder":
			svc.extReorderRefFolder(w, r, rest[0])
		default:
			writeExtError(w, http.StatusNotFound, errorNotFound, "未知参考图文件夹操作")
		}
	default:
		writeExtError(w, http.StatusNotFound, errorNotFound, "未知参考图文件夹路径")
	}
}

func (svc *service) extCreateRefFolder(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Name            string `json:"name"`
		ParentID        string `json:"parentId"`
		ExpectedVersion string `json:"expectedVersion"`
	}
	if !decodeExtBody(w, r, externalAPIMaxJSONBytes, &body) {
		return
	}
	name := strings.TrimSpace(body.Name)
	if name == "" {
		writeExtError(w, http.StatusBadRequest, errorBadRequest, "参考图收藏夹名称不能为空")
		return
	}
	svc.dataMu.Lock()
	idxDoc, err := svc.loadRefLibraryIndexDocLocked()
	if err != nil {
		svc.dataMu.Unlock()
		writeExtDirectError(w, err)
		return
	}
	if !checkOptionalExpectedVersion(w, body.ExpectedVersion, computeVersion(idxDoc)) {
		svc.dataMu.Unlock()
		return
	}
	var parentPtr *string
	if strings.TrimSpace(body.ParentID) != "" {
		pi := findRefFolderIndex(idxDoc, body.ParentID)
		if pi < 0 {
			svc.dataMu.Unlock()
			writeExtError(w, http.StatusNotFound, errorNotFound, "父收藏夹不存在: "+body.ParentID)
			return
		}
		pid := idxDoc.Folders[pi].ID
		parentPtr = &pid
	}
	folder := refLibraryFolderDoc{ID: domainID("rlf"), Name: name, ParentID: parentPtr, At: nowMs()}
	idxDoc.Folders = append(idxDoc.Folders, folder)
	if err := svc.saveRefLibraryIndexDocLocked(idxDoc); err != nil {
		svc.dataMu.Unlock()
		writeExtDirectError(w, err)
		return
	}
	ver := computeVersion(normalizeRefLibraryIndexDoc(idxDoc))
	svc.dataMu.Unlock()

	svc.emitStorageChanged("refLibrary")
	writeExtOK(w, ver, folder)
}

func (svc *service) extPatchRefFolder(w http.ResponseWriter, r *http.Request, ref string) {
	var body struct {
		Name            *string `json:"name"`
		ParentID        *string `json:"parentId"`
		ExpectedVersion string  `json:"expectedVersion"`
		Force           bool    `json:"force"`
	}
	if !decodeExtBody(w, r, externalAPIMaxJSONBytes, &body) {
		return
	}
	svc.dataMu.Lock()
	idxDoc, err := svc.loadRefLibraryIndexDocLocked()
	if err != nil {
		svc.dataMu.Unlock()
		writeExtDirectError(w, err)
		return
	}
	if !checkOptionalExpectedVersion(w, body.ExpectedVersion, computeVersion(idxDoc)) {
		svc.dataMu.Unlock()
		return
	}
	fi := findRefFolderIndex(idxDoc, ref)
	if fi < 0 {
		svc.dataMu.Unlock()
		writeExtError(w, http.StatusNotFound, errorNotFound, "参考图收藏夹不存在: "+ref)
		return
	}
	folder := idxDoc.Folders[fi]
	if body.Name != nil {
		trimmed := strings.TrimSpace(*body.Name)
		if trimmed == "" {
			svc.dataMu.Unlock()
			writeExtError(w, http.StatusBadRequest, errorBadRequest, "收藏夹名称不能为空")
			return
		}
		folder.Name = trimmed
	}
	if body.ParentID != nil {
		parentPtr, err := resolvePatchedRefParent(idxDoc, folder.ID, *body.ParentID)
		if err != nil {
			svc.dataMu.Unlock()
			writeExtDirectError(w, err)
			return
		}
		folder.ParentID = parentPtr
	}
	idxDoc.Folders[fi] = folder
	if err := svc.saveRefLibraryIndexDocLocked(idxDoc); err != nil {
		svc.dataMu.Unlock()
		writeExtDirectError(w, err)
		return
	}
	ver := computeVersion(normalizeRefLibraryIndexDoc(idxDoc))
	svc.dataMu.Unlock()

	svc.emitStorageChanged("refLibrary")
	writeExtOK(w, ver, folder)
}

func resolvePatchedRefParent(idxDoc refLibraryIndexDoc, folderID, rawParent string) (*string, error) {
	targetParent := strings.TrimSpace(rawParent)
	if targetParent == "" {
		return nil, nil
	}
	pi := findRefFolderIndex(idxDoc, targetParent)
	if pi < 0 {
		return nil, newDirectError(errorNotFound, "父收藏夹不存在: "+targetParent)
	}
	pid := idxDoc.Folders[pi].ID
	if wouldCreateRefFolderCycle(idxDoc.Folders, folderID, pid) {
		return nil, newDirectError(errorBadRequest, "不能把收藏夹移动到自身或其子收藏夹下")
	}
	return &pid, nil
}

func (svc *service) extDeleteRefFolder(w http.ResponseWriter, r *http.Request, ref string) {
	var body struct {
		ExpectedVersion string `json:"expectedVersion"`
		Force           bool   `json:"force"`
	}
	if !decodeExtBody(w, r, externalAPIMaxJSONBytes, &body) {
		return
	}
	svc.dataMu.Lock()
	idxDoc, err := svc.loadRefLibraryIndexDocLocked()
	if err != nil {
		svc.dataMu.Unlock()
		writeExtDirectError(w, err)
		return
	}
	if !requireVersionOrForce(w, body.ExpectedVersion, body.Force, computeVersion(idxDoc)) {
		svc.dataMu.Unlock()
		return
	}
	fi := findRefFolderIndex(idxDoc, ref)
	if fi < 0 {
		svc.dataMu.Unlock()
		writeExtError(w, http.StatusNotFound, errorNotFound, "参考图收藏夹不存在: "+ref)
		return
	}
	removed := idxDoc.Folders[fi]
	idxDoc.Folders = append(idxDoc.Folders[:fi], idxDoc.Folders[fi+1:]...)
	for i := range idxDoc.Folders {
		if idxDoc.Folders[i].ParentID != nil && *idxDoc.Folders[i].ParentID == removed.ID {
			idxDoc.Folders[i].ParentID = removed.ParentID
		}
	}
	delete(idxDoc.FolderItemOrderByFolderID, removed.ID)
	for path, ids := range idxDoc.FolderIDsByPath {
		next := removeString(ids, removed.ID)
		if len(next) == 0 {
			delete(idxDoc.FolderIDsByPath, path)
		} else {
			idxDoc.FolderIDsByPath[path] = next
		}
	}
	if err := svc.saveRefLibraryIndexDocLocked(idxDoc); err != nil {
		svc.dataMu.Unlock()
		writeExtDirectError(w, err)
		return
	}
	ver := computeVersion(normalizeRefLibraryIndexDoc(idxDoc))
	svc.dataMu.Unlock()

	svc.emitStorageChanged("refLibrary")
	writeExtOK(w, ver, map[string]any{"deletedId": removed.ID})
}

func (svc *service) extAssignRefFolder(w http.ResponseWriter, r *http.Request, ref string) {
	var body struct {
		Paths           []string `json:"paths"`
		Mode            string   `json:"mode"` // add | remove | set
		ExpectedVersion string   `json:"expectedVersion"`
	}
	if !decodeExtBody(w, r, externalAPIMaxJSONBytes, &body) {
		return
	}
	mode := strings.ToLower(strings.TrimSpace(body.Mode))
	if mode == "" {
		mode = "add"
	}
	if mode != "add" && mode != "remove" && mode != "set" {
		writeExtError(w, http.StatusBadRequest, errorBadRequest, "mode 仅支持 add / remove / set")
		return
	}
	paths := dedupeStrings(body.Paths, 500)

	svc.dataMu.Lock()
	idxDoc, err := svc.loadRefLibraryIndexDocLocked()
	if err != nil {
		svc.dataMu.Unlock()
		writeExtDirectError(w, err)
		return
	}
	if !checkOptionalExpectedVersion(w, body.ExpectedVersion, computeVersion(idxDoc)) {
		svc.dataMu.Unlock()
		return
	}
	fi := findRefFolderIndex(idxDoc, ref)
	if fi < 0 {
		svc.dataMu.Unlock()
		writeExtError(w, http.StatusNotFound, errorNotFound, "参考图收藏夹不存在: "+ref)
		return
	}
	fid := idxDoc.Folders[fi].ID
	existingPaths, err := svc.referenceImages.list()
	if err != nil {
		svc.dataMu.Unlock()
		writeExtDirectError(w, err)
		return
	}
	if err := applyRefFolderAssignment(&idxDoc, fid, mode, paths, existingPaths); err != nil {
		svc.dataMu.Unlock()
		writeExtDirectError(w, err)
		return
	}
	if err := svc.saveRefLibraryIndexDocLocked(idxDoc); err != nil {
		svc.dataMu.Unlock()
		writeExtDirectError(w, err)
		return
	}
	ver := computeVersion(normalizeRefLibraryIndexDoc(idxDoc))
	svc.dataMu.Unlock()

	svc.emitStorageChanged("refLibrary")
	writeExtOK(w, ver, map[string]any{"folderId": fid, "mode": mode, "paths": paths})
}

func applyRefFolderAssignment(idxDoc *refLibraryIndexDoc, fid, mode string, paths, existingPaths []string) error {
	exists := make(map[string]bool, len(existingPaths))
	for _, p := range existingPaths {
		exists[p] = true
	}
	if mode != "remove" {
		for _, p := range paths {
			if !exists[p] {
				return newDirectError(errorNotFound, "参考图不存在: "+p)
			}
		}
	}
	switch mode {
	case "add":
		for _, p := range paths {
			if !containsString(idxDoc.FolderIDsByPath[p], fid) {
				idxDoc.FolderIDsByPath[p] = append(idxDoc.FolderIDsByPath[p], fid)
			}
			idxDoc.FolderItemOrderByFolderID[fid] = append(removeString(idxDoc.FolderItemOrderByFolderID[fid], p), p)
		}
	case "remove":
		for _, p := range paths {
			next := removeString(idxDoc.FolderIDsByPath[p], fid)
			if len(next) == 0 {
				delete(idxDoc.FolderIDsByPath, p)
			} else {
				idxDoc.FolderIDsByPath[p] = next
			}
			idxDoc.FolderItemOrderByFolderID[fid] = removeString(idxDoc.FolderItemOrderByFolderID[fid], p)
		}
	case "set":
		for p, ids := range idxDoc.FolderIDsByPath {
			next := removeString(ids, fid)
			if len(next) == 0 {
				delete(idxDoc.FolderIDsByPath, p)
			} else {
				idxDoc.FolderIDsByPath[p] = next
			}
		}
		for _, p := range paths {
			idxDoc.FolderIDsByPath[p] = append(idxDoc.FolderIDsByPath[p], fid)
		}
		idxDoc.FolderItemOrderByFolderID[fid] = append([]string{}, paths...)
	}
	return nil
}

func (svc *service) extReorderRefFolder(w http.ResponseWriter, r *http.Request, ref string) {
	var body struct {
		Paths           []string `json:"paths"`
		ExpectedVersion string   `json:"expectedVersion"`
	}
	if !decodeExtBody(w, r, externalAPIMaxJSONBytes, &body) {
		return
	}
	svc.dataMu.Lock()
	idxDoc, err := svc.loadRefLibraryIndexDocLocked()
	if err != nil {
		svc.dataMu.Unlock()
		writeExtDirectError(w, err)
		return
	}
	if !checkOptionalExpectedVersion(w, body.ExpectedVersion, computeVersion(idxDoc)) {
		svc.dataMu.Unlock()
		return
	}
	fi := findRefFolderIndex(idxDoc, ref)
	if fi < 0 {
		svc.dataMu.Unlock()
		writeExtError(w, http.StatusNotFound, errorNotFound, "参考图收藏夹不存在: "+ref)
		return
	}
	fid := idxDoc.Folders[fi].ID
	idxDoc.FolderItemOrderByFolderID[fid] = dedupeStrings(body.Paths, 5000)
	if err := svc.saveRefLibraryIndexDocLocked(idxDoc); err != nil {
		svc.dataMu.Unlock()
		writeExtDirectError(w, err)
		return
	}
	ver := computeVersion(normalizeRefLibraryIndexDoc(idxDoc))
	order := idxDoc.FolderItemOrderByFolderID[fid]
	svc.dataMu.Unlock()

	svc.emitStorageChanged("refLibrary")
	writeExtOK(w, ver, map[string]any{"folderId": fid, "paths": order})
}

// ==================== Output Images ====================

func (svc *service) handleExtOutputs(w http.ResponseWriter, r *http.Request, segs []string) {
	if len(segs) == 1 {
		switch r.Method {
		case http.MethodGet:
			paths, err := svc.outputImages.list()
			if err != nil {
				writeExtDirectError(w, err)
				return
			}
			writeExtOK(w, computeVersion(paths), map[string]any{
				"outputDir": svc.outputImages.currentRootDir(),
				"paths":     paths,
				"total":     len(paths),
			})
		case http.MethodDelete:
			svc.extDeleteOutputs(w, r)
		default:
			writeExtMethodNotAllowed(w, http.MethodGet, http.MethodDelete)
		}
		return
	}
	if len(segs) != 2 {
		writeExtError(w, http.StatusNotFound, errorNotFound, "未知出图路径")
		return
	}
	switch segs[1] {
	case "dir":
		svc.extOutputDir(w, r)
	case "content":
		svc.extOutputContent(w, r)
	case "import":
		svc.extImportOutput(w, r)
	case "export":
		svc.extExportOutputs(w, r)
	case "to-ref":
		svc.extOutputsToRef(w, r)
	default:
		writeExtError(w, http.StatusNotFound, errorNotFound, "未知出图操作: "+segs[1])
	}
}

func (svc *service) extOutputDir(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		writeExtOK(w, "", map[string]any{"outputDir": svc.outputImages.currentRootDir()})
	case http.MethodPut:
		var body struct {
			OutputDir string `json:"outputDir"`
		}
		if !decodeExtBody(w, r, externalAPIMaxJSONBytes, &body) {
			return
		}
		if err := ensureWritableOutputDir(body.OutputDir); err != nil {
			writeExtDirectError(w, err)
			return
		}
		svc.outputImages.setRootDir(strings.TrimSpace(body.OutputDir))
		svc.emitStorageChanged("outputImages")
		writeExtOK(w, "", map[string]any{"outputDir": svc.outputImages.currentRootDir()})
	default:
		writeExtMethodNotAllowed(w, http.MethodGet, http.MethodPut)
	}
}

func (svc *service) extOutputContent(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeExtMethodNotAllowed(w, http.MethodGet)
		return
	}
	rel := strings.TrimSpace(r.URL.Query().Get("path"))
	dataURL, err := svc.outputImages.read(rel)
	if err != nil {
		writeExtDirectError(w, err)
		return
	}
	writeExtOK(w, "", map[string]any{"path": rel, "dataUrl": dataURL})
}

func (svc *service) extImportOutput(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeExtMethodNotAllowed(w, http.MethodPost)
		return
	}
	var body struct {
		DataURLOrBase64 string `json:"dataUrlOrBase64"`
	}
	if !decodeExtBody(w, r, externalAPIMaxUploadBytes, &body) {
		return
	}
	savedPath, err := svc.outputImages.saveBase64(body.DataURLOrBase64)
	if err != nil {
		writeExtDirectError(w, err)
		return
	}
	svc.emitStorageChanged("outputImages")
	writeExtOK(w, "", map[string]any{"savedPath": savedPath})
}

func (svc *service) extExportOutputs(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeExtMethodNotAllowed(w, http.MethodPost)
		return
	}
	var body struct {
		Paths     []string `json:"paths"`
		TargetDir string   `json:"targetDir"`
	}
	if !decodeExtBody(w, r, externalAPIMaxJSONBytes, &body) {
		return
	}
	exported, err := svc.outputImages.exportToDir(body.Paths, body.TargetDir)
	if err != nil {
		writeExtDirectError(w, err)
		return
	}
	writeExtOK(w, "", map[string]any{"exportedPaths": exported})
}

func (svc *service) extOutputsToRef(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeExtMethodNotAllowed(w, http.MethodPost)
		return
	}
	var body struct {
		Paths     []string `json:"paths"`
		FolderIDs []string `json:"folderIds"`
	}
	if !decodeExtBody(w, r, externalAPIMaxJSONBytes, &body) {
		return
	}
	paths := dedupeStrings(body.Paths, 200)
	if len(paths) == 0 {
		writeExtError(w, http.StatusBadRequest, errorBadRequest, "请指定要收藏到参考图库的出图 paths")
		return
	}

	svc.dataMu.Lock()
	idxDoc, err := svc.loadRefLibraryIndexDocLocked()
	if err != nil {
		svc.dataMu.Unlock()
		writeExtDirectError(w, err)
		return
	}
	resolvedFolderIDs, err := resolveRefFolderIDList(idxDoc, body.FolderIDs)
	if err != nil {
		svc.dataMu.Unlock()
		writeExtDirectError(w, err)
		return
	}
	savedPaths := make([]string, 0, len(paths))
	for _, outPath := range paths {
		dataURL, readErr := svc.outputImages.read(outPath)
		if readErr != nil {
			svc.dataMu.Unlock()
			writeExtDirectError(w, readErr)
			return
		}
		saved, saveErr := svc.referenceImages.saveBase64(dataURL)
		if saveErr != nil {
			svc.dataMu.Unlock()
			writeExtDirectError(w, saveErr)
			return
		}
		if len(resolvedFolderIDs) > 0 {
			idxDoc.FolderIDsByPath[saved] = append([]string{}, resolvedFolderIDs...)
			for _, fid := range resolvedFolderIDs {
				idxDoc.FolderItemOrderByFolderID[fid] = append([]string{saved}, removeString(idxDoc.FolderItemOrderByFolderID[fid], saved)...)
			}
		}
		savedPaths = append(savedPaths, saved)
	}
	if len(resolvedFolderIDs) > 0 {
		if err := svc.saveRefLibraryIndexDocLocked(idxDoc); err != nil {
			svc.dataMu.Unlock()
			writeExtDirectError(w, err)
			return
		}
	}
	ver := computeVersion(normalizeRefLibraryIndexDoc(idxDoc))
	svc.dataMu.Unlock()

	svc.emitStorageChanged("refLibrary")
	writeExtOK(w, ver, map[string]any{"savedPaths": savedPaths, "folderIds": resolvedFolderIDs})
}

func (svc *service) extDeleteOutputs(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Paths           []string `json:"paths"`
		ExpectedVersion string   `json:"expectedVersion"`
		Force           bool     `json:"force"`
	}
	if !decodeExtBody(w, r, externalAPIMaxJSONBytes, &body) {
		return
	}
	paths := dedupeStrings(body.Paths, 500)
	if len(paths) == 0 {
		writeExtError(w, http.StatusBadRequest, errorBadRequest, "请指定要删除的出图 paths")
		return
	}
	currentPaths, err := svc.outputImages.list()
	if err != nil {
		writeExtDirectError(w, err)
		return
	}
	if !requireVersionOrForce(w, body.ExpectedVersion, body.Force, computeVersion(currentPaths)) {
		return
	}
	for _, p := range paths {
		if err := svc.outputImages.delete(p); err != nil {
			writeExtDirectError(w, err)
			return
		}
	}
	svc.emitStorageChanged("outputImages")
	writeExtOK(w, "", map[string]any{"deletedPaths": paths})
}
