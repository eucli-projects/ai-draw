package main

import (
	"net/http"
	"strings"
)

func (svc *service) handleExtHealth(w http.ResponseWriter, r *http.Request, segs []string) {
	if len(segs) != 1 {
		writeExtError(w, http.StatusNotFound, errorNotFound, "未知路径")
		return
	}
	if r.Method != http.MethodGet {
		writeExtMethodNotAllowed(w, http.MethodGet)
		return
	}

	svc.dataMu.Lock()
	settings, errSettings := svc.loadSettingsDocLocked()
	promptLib, errPrompt := svc.loadPromptLibraryDocLocked()
	refIndex, errRef := svc.loadRefLibraryIndexDocLocked()
	workflows, errWF := svc.loadComfyWorkflowsDocLocked()
	svc.dataMu.Unlock()
	if errSettings != nil || errPrompt != nil || errRef != nil || errWF != nil {
		writeExtError(w, http.StatusInternalServerError, errorStorageFailed, "读取应用状态失败")
		return
	}

	refPaths, _ := svc.referenceImages.list()
	outPaths, _ := svc.outputImages.list()
	tasks := svc.generation.registry.list(200)
	runningCount := 0
	for _, t := range tasks {
		if !isTerminalTaskStatus(t.Status) {
			runningCount++
		}
	}
	promptCount := 0
	for _, f := range promptLib.Folders {
		promptCount += len(f.Prompts)
	}

	writeExtOK(w, "", map[string]any{
		"service":               "ai-draw",
		"apiVersion":            1,
		"outputDir":             svc.outputImages.currentRootDir(),
		"activeProviderId":      settings.ActiveProviderID,
		"activeComfyProviderId": settings.ActiveComfyProviderID,
		"activeWorkflowId":      workflows.ActiveWorkflowID,
		"counts": map[string]int{
			"providers":      len(settings.Providers),
			"comfyProviders": len(settings.ComfyProviders),
			"workflows":      len(workflows.Workflows),
			"promptFolders":  len(promptLib.Folders),
			"prompts":        promptCount,
			"refImages":      len(refPaths),
			"refFolders":     len(refIndex.Folders),
			"outputImages":   len(outPaths),
			"runningTasks":   runningCount,
		},
	})
}

func (svc *service) handleExtSettings(w http.ResponseWriter, r *http.Request, segs []string) {
	if len(segs) != 1 {
		writeExtError(w, http.StatusNotFound, errorNotFound, "未知路径")
		return
	}
	switch r.Method {
	case http.MethodGet:
		svc.extGetSettings(w, r)
	case http.MethodPatch:
		svc.extPatchSettings(w, r)
	default:
		writeExtMethodNotAllowed(w, http.MethodGet, http.MethodPatch)
	}
}

func (svc *service) extGetSettings(w http.ResponseWriter, r *http.Request) {
	reveal := queryBool(r, "revealSecrets")
	svc.dataMu.Lock()
	doc, err := svc.loadSettingsDocLocked()
	svc.dataMu.Unlock()
	if err != nil {
		writeExtDirectError(w, err)
		return
	}
	writeExtOK(w, computeVersion(doc), presentSettingsDoc(doc, reveal))
}

func presentSettingsDoc(doc aiDrawSettingsDoc, reveal bool) map[string]any {
	providers := make([]map[string]any, 0, len(doc.Providers))
	for _, p := range doc.Providers {
		providers = append(providers, presentProvider(p, reveal))
	}
	comfy := make([]map[string]any, 0, len(doc.ComfyProviders))
	for _, cp := range doc.ComfyProviders {
		comfy = append(comfy, presentComfyProvider(cp, reveal))
	}
	return map[string]any{
		"version":               doc.Version,
		"autoSave":              doc.AutoSave,
		"shrinkRefImages":       doc.ShrinkRefImages,
		"debugMode":             doc.DebugMode,
		"uiMode":                doc.UIMode,
		"promptHistoryLimit":    doc.PromptHistoryLimit,
		"taskHistoryLimit":      doc.TaskHistoryLimit,
		"requestTimeoutSec":     doc.RequestTimeoutSec,
		"promptHistoryCount":    len(doc.PromptHistory),
		"activeProviderId":      doc.ActiveProviderID,
		"providers":             providers,
		"activeComfyProviderId": doc.ActiveComfyProviderID,
		"comfyProviders":        comfy,
	}
}

type patchSettingsBody struct {
	AutoSave              *bool   `json:"autoSave"`
	ShrinkRefImages       *bool   `json:"shrinkRefImages"`
	DebugMode             *bool   `json:"debugMode"`
	UIMode                *string `json:"uiMode"`
	PromptHistoryLimit    *int    `json:"promptHistoryLimit"`
	TaskHistoryLimit      *int    `json:"taskHistoryLimit"`
	RequestTimeoutSec     *int    `json:"requestTimeoutSec"`
	ActiveProviderID      *string `json:"activeProviderId"`
	ActiveComfyProviderID *string `json:"activeComfyProviderId"`
	ExpectedVersion       string  `json:"expectedVersion"`
}

func (svc *service) extPatchSettings(w http.ResponseWriter, r *http.Request) {
	var body patchSettingsBody
	if !decodeExtBody(w, r, externalAPIMaxJSONBytes, &body) {
		return
	}
	svc.dataMu.Lock()
	doc, err := svc.loadSettingsDocLocked()
	if err != nil {
		svc.dataMu.Unlock()
		writeExtDirectError(w, err)
		return
	}
	if !checkOptionalExpectedVersion(w, body.ExpectedVersion, computeVersion(doc)) {
		svc.dataMu.Unlock()
		return
	}
	if err := applySettingsPatch(&doc, body); err != nil {
		svc.dataMu.Unlock()
		writeExtDirectError(w, err)
		return
	}
	if err := svc.saveSettingsDocLocked(doc); err != nil {
		svc.dataMu.Unlock()
		writeExtDirectError(w, err)
		return
	}
	doc = normalizeSettingsDoc(doc)
	ver := computeVersion(doc)
	svc.dataMu.Unlock()

	svc.emitStorageChanged("settings")
	writeExtOK(w, ver, presentSettingsDoc(doc, false))
}

func applySettingsPatch(doc *aiDrawSettingsDoc, body patchSettingsBody) error {
	if body.AutoSave != nil {
		doc.AutoSave = *body.AutoSave
	}
	if body.ShrinkRefImages != nil {
		doc.ShrinkRefImages = *body.ShrinkRefImages
	}
	if body.DebugMode != nil {
		doc.DebugMode = *body.DebugMode
	}
	if body.UIMode != nil {
		if !isValidUIMode(*body.UIMode) {
			return newDirectError(errorBadRequest, "uiMode 无效，仅支持 normal / local-edit / comfyui")
		}
		doc.UIMode = strings.TrimSpace(*body.UIMode)
	}
	if body.PromptHistoryLimit != nil {
		doc.PromptHistoryLimit = clampInt(*body.PromptHistoryLimit, 1, maxPromptHistoryLimit, defaultPromptHistoryLimit)
	}
	if body.TaskHistoryLimit != nil {
		doc.TaskHistoryLimit = clampInt(*body.TaskHistoryLimit, 1, maxTaskHistoryLimit, defaultTaskHistoryLimit)
	}
	if body.RequestTimeoutSec != nil {
		if *body.RequestTimeoutSec < minRequestTimeoutSec {
			return newDirectError(errorBadRequest, "requestTimeoutSec 不能小于 5 秒")
		}
		doc.RequestTimeoutSec = *body.RequestTimeoutSec
	}
	if body.ActiveProviderID != nil {
		idx := findProviderIndex(doc.Providers, *body.ActiveProviderID)
		if idx < 0 {
			return newDirectError(errorNotFound, "指定的绘图供应商不存在")
		}
		doc.ActiveProviderID = doc.Providers[idx].ID
	}
	if body.ActiveComfyProviderID != nil {
		idx := findComfyProviderIndex(doc.ComfyProviders, *body.ActiveComfyProviderID)
		if idx < 0 {
			return newDirectError(errorNotFound, "指定的 ComfyUI 供应商不存在")
		}
		doc.ActiveComfyProviderID = doc.ComfyProviders[idx].ID
	}
	return nil
}

func (svc *service) handleExtPromptHistory(w http.ResponseWriter, r *http.Request, segs []string) {
	if len(segs) != 1 {
		writeExtError(w, http.StatusNotFound, errorNotFound, "未知路径")
		return
	}
	switch r.Method {
	case http.MethodGet:
		svc.dataMu.Lock()
		doc, err := svc.loadSettingsDocLocked()
		svc.dataMu.Unlock()
		if err != nil {
			writeExtDirectError(w, err)
			return
		}
		writeExtOK(w, computeVersion(doc), map[string]any{
			"items": doc.PromptHistory,
			"limit": doc.PromptHistoryLimit,
		})
	case http.MethodPost:
		svc.extAddPromptHistory(w, r)
	case http.MethodDelete:
		svc.extDeletePromptHistory(w, r)
	default:
		writeExtMethodNotAllowed(w, http.MethodGet, http.MethodPost, http.MethodDelete)
	}
}

func (svc *service) extAddPromptHistory(w http.ResponseWriter, r *http.Request) {
	var body struct {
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
	doc, err := svc.loadSettingsDocLocked()
	if err != nil {
		svc.dataMu.Unlock()
		writeExtDirectError(w, err)
		return
	}
	if !checkOptionalExpectedVersion(w, body.ExpectedVersion, computeVersion(doc)) {
		svc.dataMu.Unlock()
		return
	}
	doc.PromptHistory = normalizePromptHistoryItems(append(doc.PromptHistory, text), doc.PromptHistoryLimit)
	if err := svc.saveSettingsDocLocked(doc); err != nil {
		svc.dataMu.Unlock()
		writeExtDirectError(w, err)
		return
	}
	ver := computeVersion(doc)
	svc.dataMu.Unlock()

	svc.emitStorageChanged("settings")
	writeExtOK(w, ver, map[string]any{"items": doc.PromptHistory, "limit": doc.PromptHistoryLimit})
}

func (svc *service) extDeletePromptHistory(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Texts           []string `json:"texts"`
		Clear           bool     `json:"clear"`
		ExpectedVersion string   `json:"expectedVersion"`
		Force           bool     `json:"force"`
	}
	if !decodeExtBody(w, r, externalAPIMaxJSONBytes, &body) {
		return
	}
	if !body.Clear && len(body.Texts) == 0 {
		writeExtError(w, http.StatusBadRequest, errorBadRequest, "请指定要删除的 texts 或设置 clear=true")
		return
	}
	svc.dataMu.Lock()
	doc, err := svc.loadSettingsDocLocked()
	if err != nil {
		svc.dataMu.Unlock()
		writeExtDirectError(w, err)
		return
	}
	if !requireVersionOrForce(w, body.ExpectedVersion, body.Force, computeVersion(doc)) {
		svc.dataMu.Unlock()
		return
	}
	if body.Clear {
		doc.PromptHistory = []string{}
	} else {
		drop := make(map[string]bool, len(body.Texts))
		for _, t := range body.Texts {
			drop[strings.TrimSpace(t)] = true
		}
		kept := make([]string, 0, len(doc.PromptHistory))
		for _, item := range doc.PromptHistory {
			if !drop[item] {
				kept = append(kept, item)
			}
		}
		doc.PromptHistory = kept
	}
	if err := svc.saveSettingsDocLocked(doc); err != nil {
		svc.dataMu.Unlock()
		writeExtDirectError(w, err)
		return
	}
	ver := computeVersion(doc)
	svc.dataMu.Unlock()

	svc.emitStorageChanged("settings")
	writeExtOK(w, ver, map[string]any{"items": doc.PromptHistory, "count": len(doc.PromptHistory)})
}

func (svc *service) handleExtProviders(w http.ResponseWriter, r *http.Request, segs []string) {
	switch len(segs) {
	case 1:
		switch r.Method {
		case http.MethodGet:
			svc.extListProviders(w, r)
		case http.MethodPost:
			svc.extAddProvider(w, r)
		default:
			writeExtMethodNotAllowed(w, http.MethodGet, http.MethodPost)
		}
	case 2:
		ref := segs[1]
		switch r.Method {
		case http.MethodGet:
			svc.extGetProvider(w, r, ref)
		case http.MethodPatch:
			svc.extPatchProvider(w, r, ref)
		case http.MethodDelete:
			svc.extDeleteProvider(w, r, ref)
		default:
			writeExtMethodNotAllowed(w, http.MethodGet, http.MethodPatch, http.MethodDelete)
		}
	case 3:
		if r.Method != http.MethodPost {
			writeExtMethodNotAllowed(w, http.MethodPost)
			return
		}
		switch segs[2] {
		case "activate":
			svc.extActivateProvider(w, r, segs[1])
		case "duplicate":
			svc.extDuplicateProvider(w, r, segs[1])
		default:
			writeExtError(w, http.StatusNotFound, errorNotFound, "未知供应商操作: "+segs[2])
		}
	default:
		writeExtError(w, http.StatusNotFound, errorNotFound, "未知路径")
	}
}

func findProviderIndex(providers []generationProvider, ref string) int {
	target := strings.TrimSpace(ref)
	if target == "" {
		return -1
	}
	for i, p := range providers {
		if p.ID == target {
			return i
		}
	}
	for i, p := range providers {
		if strings.EqualFold(strings.TrimSpace(p.Name), target) {
			return i
		}
	}
	return -1
}

func (svc *service) extListProviders(w http.ResponseWriter, r *http.Request) {
	reveal := queryBool(r, "revealSecrets")
	svc.dataMu.Lock()
	doc, err := svc.loadSettingsDocLocked()
	svc.dataMu.Unlock()
	if err != nil {
		writeExtDirectError(w, err)
		return
	}
	items := make([]map[string]any, 0, len(doc.Providers))
	for _, p := range doc.Providers {
		items = append(items, presentProvider(p, reveal))
	}
	writeExtOK(w, computeVersion(doc), map[string]any{
		"activeProviderId": doc.ActiveProviderID,
		"items":            items,
	})
}

func (svc *service) extGetProvider(w http.ResponseWriter, r *http.Request, ref string) {
	reveal := queryBool(r, "revealSecrets")
	svc.dataMu.Lock()
	doc, err := svc.loadSettingsDocLocked()
	svc.dataMu.Unlock()
	if err != nil {
		writeExtDirectError(w, err)
		return
	}
	idx := resolveProviderRef(doc, ref)
	if idx < 0 {
		writeExtError(w, http.StatusNotFound, errorNotFound, "绘图供应商不存在: "+ref)
		return
	}
	writeExtOK(w, computeVersion(doc), presentProvider(doc.Providers[idx], reveal))
}

func resolveProviderRef(doc aiDrawSettingsDoc, ref string) int {
	if strings.EqualFold(strings.TrimSpace(ref), "active") {
		return findProviderIndex(doc.Providers, doc.ActiveProviderID)
	}
	return findProviderIndex(doc.Providers, ref)
}

func (svc *service) extAddProvider(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Name             string   `json:"name"`
		BaseURL          string   `json:"baseUrl"`
		APIKey           string   `json:"apiKey"`
		Protocol         string   `json:"protocol"`
		Models           []string `json:"models"`
		Model            string   `json:"model"`
		CustomModel      string   `json:"customModel"`
		ChatSystemPrompt string   `json:"chatSystemPrompt"`
		SetActive        bool     `json:"setActive"`
		ExpectedVersion  string   `json:"expectedVersion"`
	}
	if !decodeExtBody(w, r, externalAPIMaxJSONBytes, &body) {
		return
	}
	baseURL, err := validateHTTPBaseURL(body.BaseURL, "Base URL")
	if err != nil {
		writeExtDirectError(w, err)
		return
	}
	if body.Protocol != "" && body.Protocol != "images" && body.Protocol != "chat" {
		writeExtError(w, http.StatusBadRequest, errorBadRequest, "protocol 仅支持 images 或 chat")
		return
	}
	models := dedupeStrings(body.Models, 200)
	model := strings.TrimSpace(body.Model)
	customModel := strings.TrimSpace(body.CustomModel)
	if model != "" && model != "__custom__" && !containsString(models, model) {
		models = append(models, model)
	}
	prov := normalizeProviderDoc(generationProvider{
		ID:               domainID("prov"),
		Name:             body.Name,
		BaseURL:          baseURL,
		APIKey:           strings.TrimSpace(body.APIKey),
		Protocol:         body.Protocol,
		Models:           models,
		Model:            model,
		CustomModel:      customModel,
		ChatSystemPrompt: body.ChatSystemPrompt,
	})

	svc.dataMu.Lock()
	doc, err := svc.loadSettingsDocLocked()
	if err != nil {
		svc.dataMu.Unlock()
		writeExtDirectError(w, err)
		return
	}
	if !checkOptionalExpectedVersion(w, body.ExpectedVersion, computeVersion(doc)) {
		svc.dataMu.Unlock()
		return
	}
	doc.Providers = append(doc.Providers, prov)
	if body.SetActive {
		doc.ActiveProviderID = prov.ID
	}
	if err := svc.saveSettingsDocLocked(doc); err != nil {
		svc.dataMu.Unlock()
		writeExtDirectError(w, err)
		return
	}
	ver := computeVersion(normalizeSettingsDoc(doc))
	svc.dataMu.Unlock()

	svc.emitStorageChanged("settings")
	writeExtOK(w, ver, presentProvider(prov, false))
}

type patchProviderBody struct {
	Name             *string  `json:"name"`
	BaseURL          *string  `json:"baseUrl"`
	APIKey           *string  `json:"apiKey"`
	Protocol         *string  `json:"protocol"`
	Models           []string `json:"models"`
	ModelsProvided   bool     `json:"replaceModels"`
	Model            *string  `json:"model"`
	CustomModel      *string  `json:"customModel"`
	ChatSystemPrompt *string  `json:"chatSystemPrompt"`
	ExpectedVersion  string   `json:"expectedVersion"`
	Force            bool     `json:"force"`
}

func (svc *service) extPatchProvider(w http.ResponseWriter, r *http.Request, ref string) {
	var body patchProviderBody
	if !decodeExtBody(w, r, externalAPIMaxJSONBytes, &body) {
		return
	}
	svc.dataMu.Lock()
	doc, err := svc.loadSettingsDocLocked()
	if err != nil {
		svc.dataMu.Unlock()
		writeExtDirectError(w, err)
		return
	}
	if !checkOptionalExpectedVersion(w, body.ExpectedVersion, computeVersion(doc)) {
		svc.dataMu.Unlock()
		return
	}
	idx := resolveProviderRef(doc, ref)
	if idx < 0 {
		svc.dataMu.Unlock()
		writeExtError(w, http.StatusNotFound, errorNotFound, "绘图供应商不存在: "+ref)
		return
	}
	updated, err := applyProviderPatch(doc.Providers[idx], body)
	if err != nil {
		svc.dataMu.Unlock()
		writeExtDirectError(w, err)
		return
	}
	doc.Providers[idx] = updated
	if err := svc.saveSettingsDocLocked(doc); err != nil {
		svc.dataMu.Unlock()
		writeExtDirectError(w, err)
		return
	}
	ver := computeVersion(normalizeSettingsDoc(doc))
	svc.dataMu.Unlock()

	svc.emitStorageChanged("settings")
	writeExtOK(w, ver, presentProvider(updated, false))
}

func applyProviderPatch(cur generationProvider, body patchProviderBody) (generationProvider, error) {
	if body.Name != nil {
		cur.Name = strings.TrimSpace(*body.Name)
	}
	if body.BaseURL != nil {
		u, err := validateHTTPBaseURL(*body.BaseURL, "Base URL")
		if err != nil {
			return cur, err
		}
		cur.BaseURL = u
	}
	if body.APIKey != nil {
		cur.APIKey = strings.TrimSpace(*body.APIKey)
	}
	if body.Protocol != nil {
		if *body.Protocol != "images" && *body.Protocol != "chat" {
			return cur, newDirectError(errorBadRequest, "protocol 仅支持 images 或 chat")
		}
		cur.Protocol = *body.Protocol
	}
	if body.ModelsProvided || len(body.Models) > 0 {
		cur.Models = dedupeStrings(body.Models, 200)
	}
	if body.Model != nil {
		cur.Model = strings.TrimSpace(*body.Model)
		if cur.Model != "" && cur.Model != "__custom__" && !containsString(cur.Models, cur.Model) {
			cur.Models = append(cur.Models, cur.Model)
		}
	}
	if body.CustomModel != nil {
		cur.CustomModel = strings.TrimSpace(*body.CustomModel)
	}
	if body.ChatSystemPrompt != nil {
		cur.ChatSystemPrompt = *body.ChatSystemPrompt
	}
	return normalizeProviderDoc(cur), nil
}

func (svc *service) extActivateProvider(w http.ResponseWriter, r *http.Request, ref string) {
	var body struct {
		ExpectedVersion string `json:"expectedVersion"`
	}
	if !decodeExtBody(w, r, externalAPIMaxJSONBytes, &body) {
		return
	}
	svc.dataMu.Lock()
	doc, err := svc.loadSettingsDocLocked()
	if err != nil {
		svc.dataMu.Unlock()
		writeExtDirectError(w, err)
		return
	}
	if !checkOptionalExpectedVersion(w, body.ExpectedVersion, computeVersion(doc)) {
		svc.dataMu.Unlock()
		return
	}
	idx := findProviderIndex(doc.Providers, ref)
	if idx < 0 {
		svc.dataMu.Unlock()
		writeExtError(w, http.StatusNotFound, errorNotFound, "绘图供应商不存在: "+ref)
		return
	}
	doc.ActiveProviderID = doc.Providers[idx].ID
	if err := svc.saveSettingsDocLocked(doc); err != nil {
		svc.dataMu.Unlock()
		writeExtDirectError(w, err)
		return
	}
	ver := computeVersion(normalizeSettingsDoc(doc))
	target := doc.Providers[idx]
	svc.dataMu.Unlock()

	svc.emitStorageChanged("settings")
	writeExtOK(w, ver, presentProvider(target, false))
}

func (svc *service) extDuplicateProvider(w http.ResponseWriter, r *http.Request, ref string) {
	var body struct {
		Name            string `json:"name"`
		SetActive       bool   `json:"setActive"`
		ExpectedVersion string `json:"expectedVersion"`
	}
	if !decodeExtBody(w, r, externalAPIMaxJSONBytes, &body) {
		return
	}
	svc.dataMu.Lock()
	doc, err := svc.loadSettingsDocLocked()
	if err != nil {
		svc.dataMu.Unlock()
		writeExtDirectError(w, err)
		return
	}
	if !checkOptionalExpectedVersion(w, body.ExpectedVersion, computeVersion(doc)) {
		svc.dataMu.Unlock()
		return
	}
	idx := resolveProviderRef(doc, ref)
	if idx < 0 {
		svc.dataMu.Unlock()
		writeExtError(w, http.StatusNotFound, errorNotFound, "绘图供应商不存在: "+ref)
		return
	}
	cloned := doc.Providers[idx]
	cloned.ID = domainID("prov")
	if strings.TrimSpace(body.Name) != "" {
		cloned.Name = strings.TrimSpace(body.Name)
	} else {
		cloned.Name = cloned.Name + " (副本)"
	}
	cloned.Models = append([]string{}, cloned.Models...)
	doc.Providers = append(doc.Providers, cloned)
	if body.SetActive {
		doc.ActiveProviderID = cloned.ID
	}
	if err := svc.saveSettingsDocLocked(doc); err != nil {
		svc.dataMu.Unlock()
		writeExtDirectError(w, err)
		return
	}
	ver := computeVersion(normalizeSettingsDoc(doc))
	svc.dataMu.Unlock()

	svc.emitStorageChanged("settings")
	writeExtOK(w, ver, presentProvider(cloned, false))
}

func (svc *service) extDeleteProvider(w http.ResponseWriter, r *http.Request, ref string) {
	var body struct {
		ExpectedVersion string `json:"expectedVersion"`
		Force           bool   `json:"force"`
	}
	if !decodeExtBody(w, r, externalAPIMaxJSONBytes, &body) {
		return
	}
	svc.dataMu.Lock()
	doc, err := svc.loadSettingsDocLocked()
	if err != nil {
		svc.dataMu.Unlock()
		writeExtDirectError(w, err)
		return
	}
	if !requireVersionOrForce(w, body.ExpectedVersion, body.Force, computeVersion(doc)) {
		svc.dataMu.Unlock()
		return
	}
	idx := resolveProviderRef(doc, ref)
	if idx < 0 {
		svc.dataMu.Unlock()
		writeExtError(w, http.StatusNotFound, errorNotFound, "绘图供应商不存在: "+ref)
		return
	}
	if len(doc.Providers) <= 1 {
		svc.dataMu.Unlock()
		writeExtError(w, http.StatusBadRequest, errorBadRequest, "至少需保留一个绘图供应商，无法删除最后一项")
		return
	}
	removed := doc.Providers[idx]
	doc.Providers = append(doc.Providers[:idx], doc.Providers[idx+1:]...)
	if doc.ActiveProviderID == removed.ID {
		doc.ActiveProviderID = doc.Providers[0].ID
	}
	if err := svc.saveSettingsDocLocked(doc); err != nil {
		svc.dataMu.Unlock()
		writeExtDirectError(w, err)
		return
	}
	ver := computeVersion(normalizeSettingsDoc(doc))
	activeID := doc.ActiveProviderID
	svc.dataMu.Unlock()

	svc.emitStorageChanged("settings")
	writeExtOK(w, ver, map[string]any{"deletedId": removed.ID, "activeProviderId": activeID})
}

func (svc *service) handleExtComfy(w http.ResponseWriter, r *http.Request, segs []string) {
	if len(segs) < 2 || segs[1] != "providers" {
		writeExtError(w, http.StatusNotFound, errorNotFound, "未知 ComfyUI 路由")
		return
	}
	switch len(segs) {
	case 2:
		switch r.Method {
		case http.MethodGet:
			svc.extListComfyProviders(w, r)
		case http.MethodPost:
			svc.extAddComfyProvider(w, r)
		default:
			writeExtMethodNotAllowed(w, http.MethodGet, http.MethodPost)
		}
	case 3:
		ref := segs[2]
		switch r.Method {
		case http.MethodGet:
			svc.extGetComfyProvider(w, r, ref)
		case http.MethodPatch:
			svc.extPatchComfyProvider(w, r, ref)
		case http.MethodDelete:
			svc.extDeleteComfyProvider(w, r, ref)
		default:
			writeExtMethodNotAllowed(w, http.MethodGet, http.MethodPatch, http.MethodDelete)
		}
	case 4:
		if r.Method != http.MethodPost {
			writeExtMethodNotAllowed(w, http.MethodPost)
			return
		}
		switch segs[3] {
		case "activate":
			svc.extActivateComfyProvider(w, r, segs[2])
		case "ping":
			svc.extPingComfyProvider(w, r, segs[2])
		case "object-info":
			svc.extComfyObjectInfo(w, r, segs[2])
		default:
			writeExtError(w, http.StatusNotFound, errorNotFound, "未知 ComfyUI 操作: "+segs[3])
		}
	default:
		writeExtError(w, http.StatusNotFound, errorNotFound, "未知路径")
	}
}

func findComfyProviderIndex(list []comfyProviderConfig, ref string) int {
	target := strings.TrimSpace(ref)
	if target == "" {
		return -1
	}
	for i, p := range list {
		if p.ID == target {
			return i
		}
	}
	for i, p := range list {
		if strings.EqualFold(strings.TrimSpace(p.Name), target) {
			return i
		}
	}
	return -1
}

func resolveComfyProviderRef(doc aiDrawSettingsDoc, ref string) int {
	if strings.EqualFold(strings.TrimSpace(ref), "active") || strings.TrimSpace(ref) == "" {
		return findComfyProviderIndex(doc.ComfyProviders, doc.ActiveComfyProviderID)
	}
	return findComfyProviderIndex(doc.ComfyProviders, ref)
}

func (svc *service) extListComfyProviders(w http.ResponseWriter, r *http.Request) {
	reveal := queryBool(r, "revealSecrets")
	svc.dataMu.Lock()
	doc, err := svc.loadSettingsDocLocked()
	svc.dataMu.Unlock()
	if err != nil {
		writeExtDirectError(w, err)
		return
	}
	items := make([]map[string]any, 0, len(doc.ComfyProviders))
	for _, p := range doc.ComfyProviders {
		items = append(items, presentComfyProvider(p, reveal))
	}
	writeExtOK(w, computeVersion(doc), map[string]any{
		"activeComfyProviderId": doc.ActiveComfyProviderID,
		"items":                 items,
	})
}

func (svc *service) extGetComfyProvider(w http.ResponseWriter, r *http.Request, ref string) {
	reveal := queryBool(r, "revealSecrets")
	svc.dataMu.Lock()
	doc, err := svc.loadSettingsDocLocked()
	svc.dataMu.Unlock()
	if err != nil {
		writeExtDirectError(w, err)
		return
	}
	idx := resolveComfyProviderRef(doc, ref)
	if idx < 0 {
		writeExtError(w, http.StatusNotFound, errorNotFound, "ComfyUI 供应商不存在: "+ref)
		return
	}
	writeExtOK(w, computeVersion(doc), presentComfyProvider(doc.ComfyProviders[idx], reveal))
}

func (svc *service) extAddComfyProvider(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Name            string `json:"name"`
		BaseURL         string `json:"baseUrl"`
		APIKey          string `json:"apiKey"`
		SetActive       bool   `json:"setActive"`
		ExpectedVersion string `json:"expectedVersion"`
	}
	if !decodeExtBody(w, r, externalAPIMaxJSONBytes, &body) {
		return
	}
	baseURL, err := validateHTTPBaseURL(body.BaseURL, "ComfyUI Base URL")
	if err != nil {
		writeExtDirectError(w, err)
		return
	}
	cp := normalizeComfyProviderDoc(comfyProviderConfig{
		ID:      domainID("cprov"),
		Name:    body.Name,
		BaseURL: baseURL,
		APIKey:  strings.TrimSpace(body.APIKey),
	})

	svc.dataMu.Lock()
	doc, err := svc.loadSettingsDocLocked()
	if err != nil {
		svc.dataMu.Unlock()
		writeExtDirectError(w, err)
		return
	}
	if !checkOptionalExpectedVersion(w, body.ExpectedVersion, computeVersion(doc)) {
		svc.dataMu.Unlock()
		return
	}
	doc.ComfyProviders = append(doc.ComfyProviders, cp)
	if body.SetActive {
		doc.ActiveComfyProviderID = cp.ID
	}
	if err := svc.saveSettingsDocLocked(doc); err != nil {
		svc.dataMu.Unlock()
		writeExtDirectError(w, err)
		return
	}
	ver := computeVersion(normalizeSettingsDoc(doc))
	svc.dataMu.Unlock()

	svc.emitStorageChanged("settings")
	writeExtOK(w, ver, presentComfyProvider(cp, false))
}

func (svc *service) extPatchComfyProvider(w http.ResponseWriter, r *http.Request, ref string) {
	var body struct {
		Name            *string `json:"name"`
		BaseURL         *string `json:"baseUrl"`
		APIKey          *string `json:"apiKey"`
		ExpectedVersion string  `json:"expectedVersion"`
	}
	if !decodeExtBody(w, r, externalAPIMaxJSONBytes, &body) {
		return
	}
	svc.dataMu.Lock()
	doc, err := svc.loadSettingsDocLocked()
	if err != nil {
		svc.dataMu.Unlock()
		writeExtDirectError(w, err)
		return
	}
	if !checkOptionalExpectedVersion(w, body.ExpectedVersion, computeVersion(doc)) {
		svc.dataMu.Unlock()
		return
	}
	idx := resolveComfyProviderRef(doc, ref)
	if idx < 0 {
		svc.dataMu.Unlock()
		writeExtError(w, http.StatusNotFound, errorNotFound, "ComfyUI 供应商不存在: "+ref)
		return
	}
	cp := doc.ComfyProviders[idx]
	if body.Name != nil {
		cp.Name = strings.TrimSpace(*body.Name)
	}
	if body.BaseURL != nil {
		u, err := validateHTTPBaseURL(*body.BaseURL, "ComfyUI Base URL")
		if err != nil {
			svc.dataMu.Unlock()
			writeExtDirectError(w, err)
			return
		}
		cp.BaseURL = u
	}
	if body.APIKey != nil {
		cp.APIKey = strings.TrimSpace(*body.APIKey)
	}
	cp = normalizeComfyProviderDoc(cp)
	doc.ComfyProviders[idx] = cp
	if err := svc.saveSettingsDocLocked(doc); err != nil {
		svc.dataMu.Unlock()
		writeExtDirectError(w, err)
		return
	}
	ver := computeVersion(normalizeSettingsDoc(doc))
	svc.dataMu.Unlock()

	svc.emitStorageChanged("settings")
	writeExtOK(w, ver, presentComfyProvider(cp, false))
}

func (svc *service) extActivateComfyProvider(w http.ResponseWriter, r *http.Request, ref string) {
	var body struct {
		ExpectedVersion string `json:"expectedVersion"`
	}
	if !decodeExtBody(w, r, externalAPIMaxJSONBytes, &body) {
		return
	}
	svc.dataMu.Lock()
	doc, err := svc.loadSettingsDocLocked()
	if err != nil {
		svc.dataMu.Unlock()
		writeExtDirectError(w, err)
		return
	}
	if !checkOptionalExpectedVersion(w, body.ExpectedVersion, computeVersion(doc)) {
		svc.dataMu.Unlock()
		return
	}
	idx := findComfyProviderIndex(doc.ComfyProviders, ref)
	if idx < 0 {
		svc.dataMu.Unlock()
		writeExtError(w, http.StatusNotFound, errorNotFound, "ComfyUI 供应商不存在: "+ref)
		return
	}
	doc.ActiveComfyProviderID = doc.ComfyProviders[idx].ID
	if err := svc.saveSettingsDocLocked(doc); err != nil {
		svc.dataMu.Unlock()
		writeExtDirectError(w, err)
		return
	}
	ver := computeVersion(normalizeSettingsDoc(doc))
	target := doc.ComfyProviders[idx]
	svc.dataMu.Unlock()

	svc.emitStorageChanged("settings")
	writeExtOK(w, ver, presentComfyProvider(target, false))
}

func (svc *service) extDeleteComfyProvider(w http.ResponseWriter, r *http.Request, ref string) {
	var body struct {
		ExpectedVersion string `json:"expectedVersion"`
		Force           bool   `json:"force"`
	}
	if !decodeExtBody(w, r, externalAPIMaxJSONBytes, &body) {
		return
	}
	svc.dataMu.Lock()
	doc, err := svc.loadSettingsDocLocked()
	if err != nil {
		svc.dataMu.Unlock()
		writeExtDirectError(w, err)
		return
	}
	if !requireVersionOrForce(w, body.ExpectedVersion, body.Force, computeVersion(doc)) {
		svc.dataMu.Unlock()
		return
	}
	idx := resolveComfyProviderRef(doc, ref)
	if idx < 0 {
		svc.dataMu.Unlock()
		writeExtError(w, http.StatusNotFound, errorNotFound, "ComfyUI 供应商不存在: "+ref)
		return
	}
	if len(doc.ComfyProviders) <= 1 {
		svc.dataMu.Unlock()
		writeExtError(w, http.StatusBadRequest, errorBadRequest, "至少需保留一个 ComfyUI 供应商，无法删除最后一项")
		return
	}
	removed := doc.ComfyProviders[idx]
	doc.ComfyProviders = append(doc.ComfyProviders[:idx], doc.ComfyProviders[idx+1:]...)
	if doc.ActiveComfyProviderID == removed.ID {
		doc.ActiveComfyProviderID = doc.ComfyProviders[0].ID
	}
	if err := svc.saveSettingsDocLocked(doc); err != nil {
		svc.dataMu.Unlock()
		writeExtDirectError(w, err)
		return
	}
	ver := computeVersion(normalizeSettingsDoc(doc))
	activeID := doc.ActiveComfyProviderID
	svc.dataMu.Unlock()

	svc.emitStorageChanged("settings")
	writeExtOK(w, ver, map[string]any{"deletedId": removed.ID, "activeComfyProviderId": activeID})
}

func (svc *service) extPingComfyProvider(w http.ResponseWriter, r *http.Request, ref string) {
	svc.dataMu.Lock()
	doc, err := svc.loadSettingsDocLocked()
	svc.dataMu.Unlock()
	if err != nil {
		writeExtDirectError(w, err)
		return
	}
	idx := resolveComfyProviderRef(doc, ref)
	if idx < 0 {
		writeExtError(w, http.StatusNotFound, errorNotFound, "ComfyUI 供应商不存在: "+ref)
		return
	}
	res, err := svc.generation.comfyProvider.ping(r.Context(), doc.ComfyProviders[idx])
	if err != nil {
		writeExtDirectError(w, err)
		return
	}
	writeExtOK(w, "", res)
}

func (svc *service) extComfyObjectInfo(w http.ResponseWriter, r *http.Request, ref string) {
	var body struct {
		NodeTypes []string `json:"nodeTypes"`
	}
	if !decodeExtBody(w, r, externalAPIMaxJSONBytes, &body) {
		return
	}
	svc.dataMu.Lock()
	doc, err := svc.loadSettingsDocLocked()
	svc.dataMu.Unlock()
	if err != nil {
		writeExtDirectError(w, err)
		return
	}
	idx := resolveComfyProviderRef(doc, ref)
	if idx < 0 {
		writeExtError(w, http.StatusNotFound, errorNotFound, "ComfyUI 供应商不存在: "+ref)
		return
	}
	res, err := svc.generation.comfyProvider.fetchObjectInfo(r.Context(), doc.ComfyProviders[idx], body.NodeTypes)
	if err != nil {
		writeExtDirectError(w, err)
		return
	}
	writeExtOK(w, "", res)
}
