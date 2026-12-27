package main

import (
	"net/http"
	"strings"
)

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
