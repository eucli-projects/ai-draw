package main

import (
	"net/http"
	"strings"
)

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
