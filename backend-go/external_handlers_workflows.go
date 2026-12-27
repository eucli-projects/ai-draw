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
