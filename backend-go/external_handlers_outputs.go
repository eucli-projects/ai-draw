package main

import (
	"net/http"
	"strings"
)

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
