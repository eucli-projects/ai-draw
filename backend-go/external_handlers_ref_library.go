package main

import (
	"net/http"
	"strings"
)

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
