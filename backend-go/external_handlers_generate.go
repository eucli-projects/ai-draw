package main

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

func (svc *service) handleExtGenerate(w http.ResponseWriter, r *http.Request, segs []string) {
	if len(segs) != 2 || r.Method != http.MethodPost {
		if len(segs) == 2 {
			writeExtMethodNotAllowed(w, http.MethodPost)
			return
		}
		writeExtError(w, http.StatusNotFound, errorNotFound, "未知生图路由")
		return
	}
	switch segs[1] {
	case "normal":
		svc.extGenerateNormal(w, r)
	case "local-edit":
		svc.extGenerateLocalEdit(w, r)
	case "comfy":
		svc.extGenerateComfy(w, r)
	default:
		writeExtError(w, http.StatusNotFound, errorNotFound, "不支持的生图模式: "+segs[1])
	}
}

func (svc *service) resolveGenerationProvider(doc aiDrawSettingsDoc, providerRef string, modelOverride string) (generationProvider, error) {
	ref := strings.TrimSpace(providerRef)
	if ref == "" {
		ref = "active"
	}
	idx := resolveProviderRef(doc, ref)
	if idx < 0 {
		return generationProvider{}, newDirectError(errorNotFound, "绘图供应商不存在: "+ref)
	}
	prov := doc.Providers[idx]
	if m := strings.TrimSpace(modelOverride); m != "" {
		prov.Model = m
		prov.CustomModel = m
	}
	return prov, nil
}

func (svc *service) resolveRefImagesList(refPaths []string, inline []generationRefImage) ([]generationRefImage, error) {
	out := make([]generationRefImage, 0, len(refPaths)+len(inline))
	for _, rel := range dedupeStrings(refPaths, 8) {
		dataURL, err := svc.referenceImages.read(rel)
		if err != nil {
			return nil, err
		}
		out = append(out, generationRefImage{
			Name:       filepath.Base(rel),
			DataURL:    dataURL,
			SourcePath: rel,
		})
	}
	for _, img := range inline {
		if len(out) >= 8 {
			break
		}
		if strings.TrimSpace(img.DataURL) == "" {
			continue
		}
		if strings.TrimSpace(img.Name) == "" {
			img.Name = "ref.png"
		}
		out = append(out, img)
	}
	return out, nil
}

func (svc *service) extGenerateNormal(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Prompt              string               `json:"prompt"`
		ProviderID          string               `json:"providerId"`
		Model               string               `json:"model"`
		RefImagePaths       []string             `json:"refImagePaths"`
		RefImages           []generationRefImage `json:"refImages"`
		BatchCount          int                  `json:"batchCount"`
		AutoSave            *bool                `json:"autoSave"`
		ShrinkRefImages     *bool                `json:"shrinkRefImages"`
		DebugMode           *bool                `json:"debugMode"`
		RequestTimeoutSec   int                  `json:"requestTimeoutSec"`
		RecordPromptHistory *bool                `json:"recordPromptHistory"`
	}
	if !decodeExtBody(w, r, externalAPIMaxUploadBytes, &body) {
		return
	}

	svc.dataMu.Lock()
	doc, err := svc.loadSettingsDocLocked()
	svc.dataMu.Unlock()
	if err != nil {
		writeExtDirectError(w, err)
		return
	}
	prov, err := svc.resolveGenerationProvider(doc, body.ProviderID, body.Model)
	if err != nil {
		writeExtDirectError(w, err)
		return
	}
	refs, err := svc.resolveRefImagesList(body.RefImagePaths, body.RefImages)
	if err != nil {
		writeExtDirectError(w, err)
		return
	}

	req := createNormalGenerationRequest{
		Provider:          prov,
		Prompt:            strings.TrimSpace(body.Prompt),
		RefImages:         refs,
		BatchCount:        body.BatchCount,
		AutoSave:          boolOrDefault(body.AutoSave, doc.AutoSave),
		ShrinkRefImages:   boolOrDefault(body.ShrinkRefImages, doc.ShrinkRefImages),
		DebugMode:         boolOrDefault(body.DebugMode, doc.DebugMode),
		RequestTimeoutSec: intOrDefault(body.RequestTimeoutSec, doc.RequestTimeoutSec),
	}
	raw, err := json.Marshal(map[string]any{"request": req})
	if err != nil {
		writeExtDirectError(w, err)
		return
	}
	res, err := svc.generation.createNormal(raw)
	if err != nil {
		writeExtDirectError(w, err)
		return
	}
	if boolOrDefault(body.RecordPromptHistory, true) && req.Prompt != "" {
		svc.appendPromptHistoryBestEffort(req.Prompt)
	}
	svc.recordCreatedTasks(res, prov.ID, prov.Name, resolveProviderModel(prov))
	writeExtOK(w, "", res)
}

func (svc *service) extGenerateLocalEdit(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Prompt            string               `json:"prompt"`
		ProviderID        string               `json:"providerId"`
		Model             string               `json:"model"`
		CropImage         generationCropImage  `json:"cropImage"`
		RefImagePaths     []string             `json:"refImagePaths"`
		RefImages         []generationRefImage `json:"refImages"`
		AutoSave          *bool                `json:"autoSave"`
		ShrinkRefImages   *bool                `json:"shrinkRefImages"`
		DebugMode         *bool                `json:"debugMode"`
		RequestTimeoutSec int                  `json:"requestTimeoutSec"`
	}
	if !decodeExtBody(w, r, externalAPIMaxUploadBytes, &body) {
		return
	}

	svc.dataMu.Lock()
	doc, err := svc.loadSettingsDocLocked()
	svc.dataMu.Unlock()
	if err != nil {
		writeExtDirectError(w, err)
		return
	}
	prov, err := svc.resolveGenerationProvider(doc, body.ProviderID, body.Model)
	if err != nil {
		writeExtDirectError(w, err)
		return
	}
	refs, err := svc.resolveRefImagesList(body.RefImagePaths, body.RefImages)
	if err != nil {
		writeExtDirectError(w, err)
		return
	}
	req := createLocalEditGenerationRequest{
		Provider:          prov,
		Prompt:            strings.TrimSpace(body.Prompt),
		CropImage:         body.CropImage,
		RefImages:         refs,
		AutoSave:          boolOrDefault(body.AutoSave, doc.AutoSave),
		ShrinkRefImages:   boolOrDefault(body.ShrinkRefImages, doc.ShrinkRefImages),
		DebugMode:         boolOrDefault(body.DebugMode, doc.DebugMode),
		RequestTimeoutSec: intOrDefault(body.RequestTimeoutSec, doc.RequestTimeoutSec),
	}
	raw, err := json.Marshal(map[string]any{"request": req})
	if err != nil {
		writeExtDirectError(w, err)
		return
	}
	res, err := svc.generation.createLocalEdit(raw)
	if err != nil {
		writeExtDirectError(w, err)
		return
	}
	svc.recordCreatedTasks(res, prov.ID, prov.Name, resolveProviderModel(prov))
	writeExtOK(w, "", res)
}

type extComfyUploadInput struct {
	Key       string `json:"key"`
	NodeID    string `json:"nodeId"`
	InputName string `json:"inputName"`
	Name      string `json:"name"`
	DataURL   string `json:"dataUrl"`
	RefPath   string `json:"refPath"`
}

func (svc *service) extGenerateComfy(w http.ResponseWriter, r *http.Request) {
	var body struct {
		WorkflowID        string                `json:"workflowId"`
		ComfyProviderID   string                `json:"comfyProviderId"`
		ParamOverrides    map[string]any        `json:"paramOverrides"`
		UploadImages      []extComfyUploadInput `json:"uploadImages"`
		PromptSummary     string                `json:"promptSummary"`
		AutoSave          *bool                 `json:"autoSave"`
		PreserveSubfolder *bool                 `json:"preserveSubfolder"`
		DebugMode         *bool                 `json:"debugMode"`
		RequestTimeoutSec int                   `json:"requestTimeoutSec"`
	}
	if !decodeExtBody(w, r, externalAPIMaxUploadBytes, &body) {
		return
	}

	svc.dataMu.Lock()
	settingsDoc, errSettings := svc.loadSettingsDocLocked()
	wfDoc, errWF := svc.loadComfyWorkflowsDocLocked()
	svc.dataMu.Unlock()
	if errSettings != nil {
		writeExtDirectError(w, errSettings)
		return
	}
	if errWF != nil {
		writeExtDirectError(w, errWF)
		return
	}

	cpIdx := resolveComfyProviderRef(settingsDoc, body.ComfyProviderID)
	if cpIdx < 0 {
		writeExtError(w, http.StatusNotFound, errorNotFound, "ComfyUI 供应商不存在")
		return
	}
	wfIdx := resolveWorkflowRef(wfDoc, body.WorkflowID)
	if wfIdx < 0 {
		writeExtError(w, http.StatusNotFound, errorNotFound, "未找到可用的 ComfyUI 工作流模板")
		return
	}
	tpl := wfDoc.Workflows[wfIdx]
	payload, autoSummary := buildComfyPromptPayloadFromTemplate(tpl, body.ParamOverrides)
	summary := strings.TrimSpace(body.PromptSummary)
	if summary == "" {
		summary = autoSummary
	}

	uploads, err := svc.resolveComfyUploads(body.UploadImages)
	if err != nil {
		writeExtDirectError(w, err)
		return
	}

	cp := settingsDoc.ComfyProviders[cpIdx]
	req := createComfyGenerationRequest{
		Provider:          cp,
		WorkflowName:      tpl.Name,
		PromptSummary:     summary,
		PromptPayload:     payload,
		UploadImages:      uploads,
		AutoSave:          boolOrDefault(body.AutoSave, settingsDoc.AutoSave),
		PreserveSubfolder: boolOrDefault(body.PreserveSubfolder, true),
		DebugMode:         boolOrDefault(body.DebugMode, settingsDoc.DebugMode),
		RequestTimeoutSec: intOrDefault(body.RequestTimeoutSec, settingsDoc.RequestTimeoutSec),
	}
	raw, err := json.Marshal(map[string]any{"request": req})
	if err != nil {
		writeExtDirectError(w, err)
		return
	}
	res, err := svc.generation.createComfy(raw)
	if err != nil {
		writeExtDirectError(w, err)
		return
	}
	svc.recordCreatedTasks(res, cp.ID, cp.Name, tpl.Name)
	writeExtOK(w, "", res)
}

func (svc *service) resolveComfyUploads(inputs []extComfyUploadInput) ([]comfyUploadImageInput, error) {
	out := make([]comfyUploadImageInput, 0, len(inputs))
	for _, in := range inputs {
		nodeID := strings.TrimSpace(in.NodeID)
		inputName := strings.TrimSpace(in.InputName)
		if (nodeID == "" || inputName == "") && strings.Contains(in.Key, ".") {
			parts := strings.SplitN(strings.TrimSpace(in.Key), ".", 2)
			nodeID = strings.TrimSpace(parts[0])
			inputName = strings.TrimSpace(parts[1])
		}
		if nodeID == "" || inputName == "" {
			return nil, newDirectError(errorBadRequest, "uploadImages 必须指定 nodeId+inputName 或 key(nodeId.inputName)")
		}
		dataURL := strings.TrimSpace(in.DataURL)
		name := strings.TrimSpace(in.Name)
		if dataURL == "" && strings.TrimSpace(in.RefPath) != "" {
			var err error
			dataURL, err = svc.referenceImages.read(in.RefPath)
			if err != nil {
				return nil, err
			}
			if name == "" {
				name = filepath.Base(in.RefPath)
			}
		}
		if dataURL == "" {
			return nil, newDirectError(errorBadRequest, "uploadImages 缺少图片数据")
		}
		if name == "" {
			name = "upload.png"
		}
		out = append(out, comfyUploadImageInput{
			Key:       nodeID + "." + inputName,
			NodeID:    nodeID,
			InputName: inputName,
			Name:      name,
			DataURL:   dataURL,
		})
	}
	return out, nil
}

func (svc *service) handleExtTasks(w http.ResponseWriter, r *http.Request, segs []string) {
	switch len(segs) {
	case 1:
		if r.Method != http.MethodGet {
			writeExtMethodNotAllowed(w, http.MethodGet)
			return
		}
		limit, _ := strconv.Atoi(strings.TrimSpace(r.URL.Query().Get("limit")))
		if limit <= 0 {
			limit = 50
		}
		includeImg := queryBool(r, "includeImage")
		tasks := svc.generation.registry.list(limit)
		if !includeImg {
			for i := range tasks {
				tasks[i].ImageDataURL = ""
			}
		}
		writeExtOK(w, "", map[string]any{"tasks": tasks, "total": len(tasks)})
	case 2:
		if r.Method != http.MethodGet {
			writeExtMethodNotAllowed(w, http.MethodGet)
			return
		}
		rawTask := svc.generation.registry.get(segs[1])
		if rawTask == nil {
			writeExtError(w, http.StatusNotFound, errorTaskNotFound, "任务不存在: "+segs[1])
			return
		}
		task, _ := rawTask.(generationTask)
		if !queryBool(r, "includeImage") {
			task.ImageDataURL = ""
		}
		writeExtOK(w, "", map[string]any{"task": task})
	case 3:
		switch segs[2] {
		case "wait":
			if r.Method != http.MethodGet {
				writeExtMethodNotAllowed(w, http.MethodGet)
				return
			}
			svc.extWaitTask(w, r, segs[1])
		case "cancel":
			if r.Method != http.MethodPost {
				writeExtMethodNotAllowed(w, http.MethodPost)
				return
			}
			if !svc.generation.registry.cancel(segs[1]) {
				writeExtError(w, http.StatusNotFound, errorTaskNotFound, "任务不存在: "+segs[1])
				return
			}
			writeExtOK(w, "", map[string]any{"taskId": segs[1], "canceling": true})
		default:
			writeExtError(w, http.StatusNotFound, errorNotFound, "未知任务操作: "+segs[2])
		}
	default:
		writeExtError(w, http.StatusNotFound, errorNotFound, "未知任务路径")
	}
}

func (svc *service) extWaitTask(w http.ResponseWriter, r *http.Request, taskID string) {
	timeoutSec, _ := strconv.Atoi(strings.TrimSpace(r.URL.Query().Get("timeoutSec")))
	if timeoutSec <= 0 {
		timeoutSec = defaultRequestTimeoutSec
	}
	if timeoutSec > 3600 {
		timeoutSec = 3600
	}
	ctx, cancel := context.WithTimeout(r.Context(), time.Duration(timeoutSec)*time.Second)
	defer cancel()

	task, found, err := svc.generation.registry.wait(ctx, taskID)
	if !found {
		writeExtError(w, http.StatusNotFound, errorTaskNotFound, "任务不存在: "+taskID)
		return
	}
	if err != nil {
		if errors.Is(err, context.DeadlineExceeded) {
			writeExtError(w, http.StatusRequestTimeout, errorInternal, "等待任务超时")
			return
		}
		writeExtError(w, http.StatusRequestTimeout, errorInternal, "等待任务已中断")
		return
	}
	if !queryBool(r, "includeImage") {
		task.ImageDataURL = ""
	}
	writeExtOK(w, "", map[string]any{"task": task})
}

func (svc *service) handleExtTaskHistory(w http.ResponseWriter, r *http.Request, segs []string) {
	if len(segs) != 1 {
		writeExtError(w, http.StatusNotFound, errorNotFound, "未知任务历史路径")
		return
	}
	switch r.Method {
	case http.MethodGet:
		svc.extListTaskHistory(w, r)
	case http.MethodDelete:
		svc.extDeleteTaskHistory(w, r)
	default:
		writeExtMethodNotAllowed(w, http.MethodGet, http.MethodDelete)
	}
}

func (svc *service) extListTaskHistory(w http.ResponseWriter, r *http.Request) {
	statusFilter := strings.TrimSpace(r.URL.Query().Get("status"))
	modeFilter := strings.TrimSpace(r.URL.Query().Get("mode"))
	limit, _ := strconv.Atoi(strings.TrimSpace(r.URL.Query().Get("limit")))

	svc.dataMu.Lock()
	settingsDoc, _ := svc.loadSettingsDocLocked()
	items, err := svc.loadTaskHistoryDocLocked(settingsDoc.TaskHistoryLimit)
	svc.dataMu.Unlock()
	if err != nil {
		writeExtDirectError(w, err)
		return
	}
	ver := computeVersion(items)
	filtered := make([]taskHistoryItemDoc, 0, len(items))
	for _, it := range items {
		if statusFilter != "" && it.Status != statusFilter {
			continue
		}
		if modeFilter != "" && it.Mode != modeFilter {
			continue
		}
		filtered = append(filtered, it)
		if limit > 0 && len(filtered) >= limit {
			break
		}
	}
	writeExtOK(w, ver, map[string]any{"items": filtered, "total": len(filtered)})
}

func (svc *service) extDeleteTaskHistory(w http.ResponseWriter, r *http.Request) {
	var body struct {
		IDs             []string `json:"ids"`
		Clear           bool     `json:"clear"`
		ExpectedVersion string   `json:"expectedVersion"`
		Force           bool     `json:"force"`
	}
	if !decodeExtBody(w, r, externalAPIMaxJSONBytes, &body) {
		return
	}
	if !body.Clear && len(body.IDs) == 0 {
		writeExtError(w, http.StatusBadRequest, errorBadRequest, "请指定要删除的 ids 或设置 clear=true")
		return
	}
	svc.dataMu.Lock()
	settingsDoc, _ := svc.loadSettingsDocLocked()
	items, err := svc.loadTaskHistoryDocLocked(settingsDoc.TaskHistoryLimit)
	if err != nil {
		svc.dataMu.Unlock()
		writeExtDirectError(w, err)
		return
	}
	if !requireVersionOrForce(w, body.ExpectedVersion, body.Force, computeVersion(items)) {
		svc.dataMu.Unlock()
		return
	}
	if body.Clear {
		items = []taskHistoryItemDoc{}
	} else {
		drop := make(map[string]bool, len(body.IDs))
		for _, id := range body.IDs {
			drop[strings.TrimSpace(id)] = true
		}
		kept := make([]taskHistoryItemDoc, 0, len(items))
		for _, it := range items {
			if !drop[it.ID] && !drop[it.TaskID] {
				kept = append(kept, it)
			}
		}
		items = kept
	}
	if err := svc.saveTaskHistoryDocLocked(items, settingsDoc.TaskHistoryLimit); err != nil {
		svc.dataMu.Unlock()
		writeExtDirectError(w, err)
		return
	}
	ver := computeVersion(items)
	svc.dataMu.Unlock()

	svc.emitStorageChanged("taskHistory")
	writeExtOK(w, ver, map[string]any{"remaining": len(items)})
}

func (svc *service) appendPromptHistoryBestEffort(prompt string) {
	svc.dataMu.Lock()
	doc, err := svc.loadSettingsDocLocked()
	if err == nil {
		doc.PromptHistory = normalizePromptHistoryItems(append(doc.PromptHistory, prompt), doc.PromptHistoryLimit)
		_ = svc.saveSettingsDocLocked(doc)
	}
	svc.dataMu.Unlock()
	if err == nil {
		svc.emitStorageChanged("settings")
	}
}

func (svc *service) recordCreatedTasks(res any, providerID, providerName, model string) {
	m, ok := res.(map[string]any)
	if !ok {
		return
	}
	var created []generationTask
	if t, ok := m["task"].(generationTask); ok {
		created = append(created, t)
	}
	if list, ok := m["tasks"].([]generationTask); ok {
		created = append(created, list...)
	}
	if len(created) == 0 {
		return
	}
	svc.dataMu.Lock()
	settingsDoc, _ := svc.loadSettingsDocLocked()
	items, err := svc.loadTaskHistoryDocLocked(settingsDoc.TaskHistoryLimit)
	if err == nil {
		for _, task := range created {
			items = upsertTaskHistoryDoc(items, task, providerID, providerName, model)
		}
		_ = svc.saveTaskHistoryDocLocked(items, settingsDoc.TaskHistoryLimit)
	}
	svc.dataMu.Unlock()
	if err == nil {
		svc.emitStorageChanged("taskHistory")
	}
}

func (svc *service) handleGenerationDone(task generationTask) {
	svc.dataMu.Lock()
	settingsDoc, _ := svc.loadSettingsDocLocked()
	items, err := svc.loadTaskHistoryDocLocked(settingsDoc.TaskHistoryLimit)
	if err == nil {
		items = upsertTaskHistoryDoc(items, task, task.ProviderID, task.ProviderName, task.Model)
		_ = svc.saveTaskHistoryDocLocked(items, settingsDoc.TaskHistoryLimit)
	}
	svc.dataMu.Unlock()
	if err == nil {
		svc.emitStorageChanged("taskHistory")
	}
	if task.SavedPath != "" {
		svc.emitStorageChanged("outputImages")
	}
}

func upsertTaskHistoryDoc(items []taskHistoryItemDoc, task generationTask, providerID, providerName, model string) []taskHistoryItemDoc {
	status := task.Status
	if status == generationStatusRunning {
		status = generationStatusPending
	}
	var success *bool
	switch status {
	case generationStatusSucceeded:
		v := true
		success = &v
	case generationStatusFailed:
		v := false
		success = &v
	}
	for i := range items {
		if items[i].TaskID != task.ID {
			continue
		}
		items[i].Status = status
		items[i].UpdatedAt = task.UpdatedAt
		items[i].Success = success
		items[i].FailureReason = task.Error
		return items
	}
	entry := taskHistoryItemDoc{
		ID:            domainID("th"),
		TaskID:        task.ID,
		Mode:          task.Mode,
		RequestAt:     task.CreatedAt,
		UpdatedAt:     task.UpdatedAt,
		ProviderID:    providerID,
		ProviderName:  providerName,
		Model:         model,
		Prompt:        task.Prompt,
		Status:        status,
		Success:       success,
		FailureReason: task.Error,
	}
	return append([]taskHistoryItemDoc{entry}, items...)
}

func boolOrDefault(ptr *bool, fallback bool) bool {
	if ptr != nil {
		return *ptr
	}
	return fallback
}

func intOrDefault(v int, fallback int) int {
	if v > 0 {
		return v
	}
	return fallback
}
