package main

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/url"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
)

const (
	defaultPromptHistoryLimit = 50
	maxPromptHistoryLimit     = 200
	defaultTaskHistoryLimit   = 100
	maxTaskHistoryLimit       = 500
)

type aiDrawSettingsDoc struct {
	Version               int                   `json:"version"`
	AutoSave              bool                  `json:"autoSave"`
	ShrinkRefImages       bool                  `json:"shrinkRefImages"`
	DebugMode             bool                  `json:"debugMode"`
	UIMode                string                `json:"uiMode"`
	PromptHistoryLimit    int                   `json:"promptHistoryLimit"`
	TaskHistoryLimit      int                   `json:"taskHistoryLimit"`
	RequestTimeoutSec     int                   `json:"requestTimeoutSec"`
	PromptHistory         []string              `json:"promptHistory"`
	PendingTaskID         string                `json:"pendingTaskId"`
	ActiveProviderID      string                `json:"activeProviderId"`
	Providers             []generationProvider  `json:"providers"`
	ActiveComfyProviderID string                `json:"activeComfyProviderId"`
	ComfyProviders        []comfyProviderConfig `json:"comfyProviders"`
}

type promptLibraryPromptDoc struct {
	ID   string `json:"id"`
	Text string `json:"text"`
	At   int64  `json:"at"`
}

type promptLibraryFolderDoc struct {
	ID      string                   `json:"id"`
	Name    string                   `json:"name"`
	Prompts []promptLibraryPromptDoc `json:"prompts"`
}

type promptLibraryDoc struct {
	Version        int                      `json:"version"`
	ActiveFolderID string                   `json:"activeFolderId"`
	Folders        []promptLibraryFolderDoc `json:"folders"`
}

type refLibraryFolderDoc struct {
	ID       string  `json:"id"`
	Name     string  `json:"name"`
	ParentID *string `json:"parentId"`
	At       int64   `json:"at"`
}

type refLibraryActiveViewDoc struct {
	Kind     string `json:"kind"`
	FolderID string `json:"folderId"`
}

type refLibraryIndexDoc struct {
	Version                   int                     `json:"version"`
	ActiveView                refLibraryActiveViewDoc `json:"activeView"`
	Folders                   []refLibraryFolderDoc   `json:"folders"`
	FolderIDsByPath           map[string][]string     `json:"folderIdsByPath"`
	FolderItemOrderByFolderID map[string][]string     `json:"folderItemOrderByFolderId"`
}

type comfyWorkflowNodeDoc struct {
	ClassType string         `json:"class_type"`
	Inputs    map[string]any `json:"inputs"`
	Meta      *comfyNodeMeta `json:"_meta,omitempty"`
}

type comfyNodeMeta struct {
	Title string `json:"title,omitempty"`
}

type comfyParamConfigDoc struct {
	Key       string `json:"key"`
	NodeID    string `json:"nodeId"`
	InputName string `json:"inputName"`
	NodeType  string `json:"nodeType"`
	NodeTitle string `json:"nodeTitle"`
	Label     string `json:"label"`
	Visible   bool   `json:"visible"`
	Order     int    `json:"order"`
}

type comfyWorkflowTemplateDoc struct {
	ID          string                          `json:"id"`
	Name        string                          `json:"name"`
	Description string                          `json:"description"`
	RawWorkflow map[string]comfyWorkflowNodeDoc `json:"rawWorkflow"`
	Params      []comfyParamConfigDoc           `json:"params"`
	Values      map[string]any                  `json:"values"`
	UpdatedAt   int64                           `json:"updatedAt"`
}

type comfyWorkflowLibraryDoc struct {
	Version          int                        `json:"version"`
	ActiveWorkflowID string                     `json:"activeWorkflowId"`
	Workflows        []comfyWorkflowTemplateDoc `json:"workflows"`
}

type taskHistoryItemDoc struct {
	ID            string `json:"id"`
	TaskID        string `json:"taskId"`
	Mode          string `json:"mode"`
	RequestAt     int64  `json:"requestAt"`
	UpdatedAt     int64  `json:"updatedAt"`
	ProviderID    string `json:"providerId"`
	ProviderName  string `json:"providerName"`
	Model         string `json:"model"`
	Prompt        string `json:"prompt"`
	Status        string `json:"status"`
	Success       *bool  `json:"success"`
	FailureReason string `json:"failureReason"`
}

func computeVersion(v any) string {
	raw, err := json.Marshal(v)
	if err != nil {
		return ""
	}
	sum := sha256.Sum256(raw)
	return hex.EncodeToString(sum[:])
}

func matchesExpectedVersion(expected, actual string) bool {
	exp := strings.TrimSpace(strings.ToLower(expected))
	act := strings.TrimSpace(strings.ToLower(actual))
	if exp == "" || act == "" {
		return false
	}
	if exp == act {
		return true
	}
	return len(exp) >= 8 && strings.HasPrefix(act, exp)
}

func domainID(prefix string) string {
	buf := make([]byte, 5)
	_, _ = rand.Read(buf)
	return fmt.Sprintf("%s_%s_%x", prefix, strconv.FormatInt(nowMs(), 36), buf)
}

func defaultSettingsDoc() aiDrawSettingsDoc {
	prov := generationProvider{
		ID:       "prov_default",
		Name:     "默认供应商",
		BaseURL:  "https://api.openai.com/v1",
		Protocol: "images",
		Models:   []string{},
		Model:    "__custom__",
	}
	comfy := comfyProviderConfig{
		ID:      "cprov_default",
		Name:    "默认 ComfyUI",
		BaseURL: "http://127.0.0.1:8188",
	}
	return aiDrawSettingsDoc{
		Version:               aiDrawSchemaVersion,
		AutoSave:              true,
		ShrinkRefImages:       true,
		DebugMode:             false,
		UIMode:                generationModeNormal,
		PromptHistoryLimit:    defaultPromptHistoryLimit,
		TaskHistoryLimit:      defaultTaskHistoryLimit,
		RequestTimeoutSec:     defaultRequestTimeoutSec,
		PromptHistory:         []string{},
		ActiveProviderID:      prov.ID,
		Providers:             []generationProvider{prov},
		ActiveComfyProviderID: comfy.ID,
		ComfyProviders:        []comfyProviderConfig{comfy},
	}
}

func normalizeUIMode(raw string) string {
	switch strings.TrimSpace(raw) {
	case generationModeLocalEdit:
		return generationModeLocalEdit
	case generationModeComfyUI:
		return generationModeComfyUI
	default:
		return generationModeNormal
	}
}

func isValidUIMode(raw string) bool {
	v := strings.TrimSpace(raw)
	return v == generationModeNormal || v == generationModeLocalEdit || v == generationModeComfyUI
}

func normalizeProviderDoc(p generationProvider) generationProvider {
	p.ID = strings.TrimSpace(p.ID)
	if p.ID == "" {
		p.ID = domainID("prov")
	}
	p.Name = strings.TrimSpace(p.Name)
	if p.Name == "" {
		p.Name = "供应商"
	}
	p.BaseURL = strings.TrimRight(strings.TrimSpace(p.BaseURL), "/")
	if p.BaseURL == "" {
		p.BaseURL = "https://api.openai.com/v1"
	}
	if strings.TrimSpace(p.Protocol) == "chat" {
		p.Protocol = "chat"
	} else {
		p.Protocol = "images"
	}
	p.Models = dedupeStrings(p.Models, 200)
	p.Model = strings.TrimSpace(p.Model)
	p.CustomModel = strings.TrimSpace(p.CustomModel)
	if len(p.Models) > 0 {
		if p.Model != "__custom__" && !containsString(p.Models, p.Model) {
			p.Model = p.Models[0]
		}
	} else if p.Model == "" {
		p.Model = "__custom__"
	}
	return p
}

func normalizeComfyProviderDoc(p comfyProviderConfig) comfyProviderConfig {
	p.ID = strings.TrimSpace(p.ID)
	if p.ID == "" {
		p.ID = domainID("cprov")
	}
	p.Name = strings.TrimSpace(p.Name)
	if p.Name == "" {
		p.Name = "ComfyUI 供应商"
	}
	p.BaseURL = strings.TrimRight(strings.TrimSpace(p.BaseURL), "/")
	return p
}

func normalizePromptHistoryItems(items []string, limit int) []string {
	limit = clampInt(limit, 1, maxPromptHistoryLimit, defaultPromptHistoryLimit)
	out := make([]string, 0, len(items))
	for _, raw := range items {
		text := strings.TrimSpace(raw)
		if text == "" {
			continue
		}
		out = removeString(out, text)
		out = append(out, text)
		if len(out) > limit {
			out = out[len(out)-limit:]
		}
	}
	return out
}

func (svc *service) loadSettingsDocLocked() (aiDrawSettingsDoc, error) {
	raw, err := svc.readShard("settings")
	if err != nil {
		return aiDrawSettingsDoc{}, err
	}
	if raw == nil {
		return defaultSettingsDoc(), nil
	}
	encoded, err := json.Marshal(raw)
	if err != nil {
		return aiDrawSettingsDoc{}, err
	}
	doc := defaultSettingsDoc()
	doc.Providers = nil
	doc.ComfyProviders = nil
	if err := json.Unmarshal(encoded, &doc); err != nil {
		return aiDrawSettingsDoc{}, err
	}
	return normalizeSettingsDoc(doc), nil
}

func normalizeSettingsDoc(doc aiDrawSettingsDoc) aiDrawSettingsDoc {
	doc.Version = aiDrawSchemaVersion
	doc.UIMode = normalizeUIMode(doc.UIMode)
	doc.PromptHistoryLimit = clampInt(doc.PromptHistoryLimit, 1, maxPromptHistoryLimit, defaultPromptHistoryLimit)
	doc.TaskHistoryLimit = clampInt(doc.TaskHistoryLimit, 1, maxTaskHistoryLimit, defaultTaskHistoryLimit)
	if doc.RequestTimeoutSec < minRequestTimeoutSec {
		doc.RequestTimeoutSec = defaultRequestTimeoutSec
	}
	doc.PromptHistory = normalizePromptHistoryItems(doc.PromptHistory, doc.PromptHistoryLimit)
	if len(doc.Providers) == 0 {
		doc.Providers = defaultSettingsDoc().Providers
	}
	for i := range doc.Providers {
		doc.Providers[i] = normalizeProviderDoc(doc.Providers[i])
	}
	if !hasProviderID(doc.Providers, doc.ActiveProviderID) {
		doc.ActiveProviderID = doc.Providers[0].ID
	}
	if len(doc.ComfyProviders) == 0 {
		doc.ComfyProviders = defaultSettingsDoc().ComfyProviders
	}
	for i := range doc.ComfyProviders {
		doc.ComfyProviders[i] = normalizeComfyProviderDoc(doc.ComfyProviders[i])
	}
	if !hasComfyProviderID(doc.ComfyProviders, doc.ActiveComfyProviderID) {
		doc.ActiveComfyProviderID = doc.ComfyProviders[0].ID
	}
	return doc
}

func (svc *service) saveSettingsDocLocked(doc aiDrawSettingsDoc) error {
	doc = normalizeSettingsDoc(doc)
	return svc.store.write(filepath.Join(svc.dataDir, shardFile("settings")), doc)
}

func (svc *service) loadPromptLibraryDocLocked() (promptLibraryDoc, error) {
	raw, err := svc.readShard("promptLibrary")
	if err != nil {
		return promptLibraryDoc{}, err
	}
	if raw == nil {
		return defaultPromptLibraryDoc(), nil
	}
	encoded, err := json.Marshal(raw)
	if err != nil {
		return promptLibraryDoc{}, err
	}
	var doc promptLibraryDoc
	if err := json.Unmarshal(encoded, &doc); err != nil {
		return promptLibraryDoc{}, err
	}
	return normalizePromptLibraryDoc(doc), nil
}

func defaultPromptLibraryDoc() promptLibraryDoc {
	fid := "plf_default"
	return promptLibraryDoc{
		Version:        1,
		ActiveFolderID: fid,
		Folders: []promptLibraryFolderDoc{
			{ID: fid, Name: "默认收藏夹", Prompts: []promptLibraryPromptDoc{}},
		},
	}
}

func normalizePromptLibraryDoc(doc promptLibraryDoc) promptLibraryDoc {
	doc.Version = 1
	out := make([]promptLibraryFolderDoc, 0, len(doc.Folders))
	for _, folder := range doc.Folders {
		fid := strings.TrimSpace(folder.ID)
		if fid == "" {
			fid = domainID("plf")
		}
		name := strings.TrimSpace(folder.Name)
		if name == "" {
			name = "未命名收藏夹"
		}
		prompts := make([]promptLibraryPromptDoc, 0, len(folder.Prompts))
		for _, p := range folder.Prompts {
			text := strings.TrimSpace(p.Text)
			if text == "" {
				continue
			}
			pid := strings.TrimSpace(p.ID)
			if pid == "" {
				pid = domainID("plp")
			}
			at := p.At
			if at <= 0 {
				at = nowMs()
			}
			prompts = append(prompts, promptLibraryPromptDoc{ID: pid, Text: text, At: at})
		}
		out = append(out, promptLibraryFolderDoc{ID: fid, Name: name, Prompts: prompts})
	}
	if len(out) == 0 {
		return defaultPromptLibraryDoc()
	}
	doc.Folders = out
	activeValid := false
	for _, f := range doc.Folders {
		if f.ID == doc.ActiveFolderID {
			activeValid = true
			break
		}
	}
	if !activeValid {
		doc.ActiveFolderID = doc.Folders[0].ID
	}
	return doc
}

func (svc *service) savePromptLibraryDocLocked(doc promptLibraryDoc) error {
	doc = normalizePromptLibraryDoc(doc)
	return svc.store.write(filepath.Join(svc.dataDir, shardFile("promptLibrary")), doc)
}

func defaultRefLibraryIndexDoc() refLibraryIndexDoc {
	return refLibraryIndexDoc{
		Version:                   1,
		ActiveView:                refLibraryActiveViewDoc{Kind: "all", FolderID: ""},
		Folders:                   []refLibraryFolderDoc{},
		FolderIDsByPath:           map[string][]string{},
		FolderItemOrderByFolderID: map[string][]string{},
	}
}

func (svc *service) loadRefLibraryIndexDocLocked() (refLibraryIndexDoc, error) {
	raw, err := svc.readShard("refLibraryIndex")
	if err != nil {
		return refLibraryIndexDoc{}, err
	}
	if raw == nil {
		return defaultRefLibraryIndexDoc(), nil
	}
	encoded, err := json.Marshal(raw)
	if err != nil {
		return refLibraryIndexDoc{}, err
	}
	doc := defaultRefLibraryIndexDoc()
	if err := json.Unmarshal(encoded, &doc); err != nil {
		return refLibraryIndexDoc{}, err
	}
	return normalizeRefLibraryIndexDoc(doc), nil
}

func normalizeRefLibraryIndexDoc(doc refLibraryIndexDoc) refLibraryIndexDoc {
	doc.Version = 1
	if doc.Folders == nil {
		doc.Folders = []refLibraryFolderDoc{}
	}
	validFolders := map[string]bool{}
	dedupFolders := make([]refLibraryFolderDoc, 0, len(doc.Folders))
	for _, f := range doc.Folders {
		fid := strings.TrimSpace(f.ID)
		if fid == "" {
			fid = domainID("rlf")
		}
		if validFolders[fid] {
			continue
		}
		validFolders[fid] = true
		f.ID = fid
		f.Name = strings.TrimSpace(f.Name)
		if f.Name == "" {
			f.Name = "未命名收藏夹"
		}
		if f.At <= 0 {
			f.At = nowMs()
		}
		dedupFolders = append(dedupFolders, f)
	}
	for i := range dedupFolders {
		if dedupFolders[i].ParentID != nil {
			pid := strings.TrimSpace(*dedupFolders[i].ParentID)
			if pid == "" || pid == dedupFolders[i].ID || !validFolders[pid] {
				dedupFolders[i].ParentID = nil
			} else {
				copyID := pid
				dedupFolders[i].ParentID = &copyID
			}
		}
	}
	doc.Folders = dedupFolders

	nextByPath := map[string][]string{}
	for path, ids := range doc.FolderIDsByPath {
		trimmedPath := strings.TrimSpace(path)
		if trimmedPath == "" {
			continue
		}
		kept := make([]string, 0, len(ids))
		for _, fid := range dedupeStrings(ids, 50) {
			if validFolders[fid] {
				kept = append(kept, fid)
			}
		}
		if len(kept) > 0 {
			nextByPath[trimmedPath] = kept
		}
	}
	doc.FolderIDsByPath = nextByPath

	nextOrder := map[string][]string{}
	for fid, order := range doc.FolderItemOrderByFolderID {
		if !validFolders[fid] {
			continue
		}
		kept := dedupeStrings(order, 5000)
		if len(kept) > 0 {
			nextOrder[fid] = kept
		}
	}
	doc.FolderItemOrderByFolderID = nextOrder

	if doc.ActiveView.Kind != "folder" || !validFolders[doc.ActiveView.FolderID] {
		doc.ActiveView = refLibraryActiveViewDoc{Kind: "all", FolderID: ""}
	}
	return doc
}

func (svc *service) saveRefLibraryIndexDocLocked(doc refLibraryIndexDoc) error {
	doc = normalizeRefLibraryIndexDoc(doc)
	return svc.store.write(filepath.Join(svc.dataDir, shardFile("refLibraryIndex")), doc)
}

func wouldCreateRefFolderCycle(folders []refLibraryFolderDoc, folderID string, targetParentID string) bool {
	if targetParentID == "" {
		return false
	}
	if targetParentID == folderID {
		return true
	}
	parentByID := make(map[string]string, len(folders))
	for _, f := range folders {
		if f.ParentID != nil {
			parentByID[f.ID] = *f.ParentID
		}
	}
	seen := map[string]bool{folderID: true}
	cur := targetParentID
	for cur != "" {
		if seen[cur] {
			return true
		}
		seen[cur] = true
		cur = parentByID[cur]
	}
	return false
}

func (svc *service) loadTaskHistoryDocLocked(limit int) ([]taskHistoryItemDoc, error) {
	raw, err := svc.readShard("taskHistory")
	if err != nil {
		return nil, err
	}
	if raw == nil {
		return []taskHistoryItemDoc{}, nil
	}
	encoded, err := json.Marshal(raw)
	if err != nil {
		return nil, err
	}
	var items []taskHistoryItemDoc
	if err := json.Unmarshal(encoded, &items); err != nil {
		return nil, err
	}
	if items == nil {
		items = []taskHistoryItemDoc{}
	}
	sort.Slice(items, func(i, j int) bool {
		if items[i].RequestAt != items[j].RequestAt {
			return items[i].RequestAt > items[j].RequestAt
		}
		return items[i].UpdatedAt > items[j].UpdatedAt
	})
	limit = clampInt(limit, 1, maxTaskHistoryLimit, defaultTaskHistoryLimit)
	if len(items) > limit {
		items = items[:limit]
	}
	return items, nil
}

func (svc *service) saveTaskHistoryDocLocked(items []taskHistoryItemDoc, limit int) error {
	if items == nil {
		items = []taskHistoryItemDoc{}
	}
	limit = clampInt(limit, 1, maxTaskHistoryLimit, defaultTaskHistoryLimit)
	if len(items) > limit {
		items = items[:limit]
	}
	return svc.store.write(filepath.Join(svc.dataDir, shardFile("taskHistory")), items)
}

func maskSecret(secret string) string {
	trimmed := strings.TrimSpace(secret)
	if trimmed == "" {
		return ""
	}
	if len(trimmed) <= 8 {
		return "****"
	}
	return trimmed[:4] + "****" + trimmed[len(trimmed)-4:]
}

func presentProvider(p generationProvider, revealSecrets bool) map[string]any {
	apiKey := maskSecret(p.APIKey)
	if revealSecrets {
		apiKey = p.APIKey
	}
	return map[string]any{
		"id":               p.ID,
		"name":             p.Name,
		"baseUrl":          p.BaseURL,
		"apiKey":           apiKey,
		"hasApiKey":        strings.TrimSpace(p.APIKey) != "",
		"protocol":         p.Protocol,
		"models":           p.Models,
		"model":            p.Model,
		"customModel":      p.CustomModel,
		"resolvedModel":    resolveProviderModel(p),
		"chatSystemPrompt": p.ChatSystemPrompt,
	}
}

func presentComfyProvider(p comfyProviderConfig, revealSecrets bool) map[string]any {
	apiKey := maskSecret(p.APIKey)
	if revealSecrets {
		apiKey = p.APIKey
	}
	return map[string]any{
		"id":        p.ID,
		"name":      p.Name,
		"baseUrl":   p.BaseURL,
		"apiKey":    apiKey,
		"hasApiKey": strings.TrimSpace(p.APIKey) != "",
	}
}

func validateHTTPBaseURL(raw string, label string) (string, error) {
	trimmed := strings.TrimRight(strings.TrimSpace(raw), "/")
	if trimmed == "" {
		return "", newDirectError(errorBadRequest, label+"不能为空")
	}
	parsed, err := url.Parse(trimmed)
	if err != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") || strings.TrimSpace(parsed.Host) == "" {
		return "", newDirectError(errorBadRequest, label+"必须是有效的 http:// 或 https:// 地址")
	}
	return trimmed, nil
}

func cloneMap(v any) map[string]any {
	raw, ok := v.(map[string]any)
	if !ok {
		return map[string]any{}
	}
	encoded, err := json.Marshal(raw)
	if err != nil {
		return map[string]any{}
	}
	var out map[string]any
	if err := json.Unmarshal(encoded, &out); err != nil || out == nil {
		return map[string]any{}
	}
	return out
}

func sortedMapKeys(m map[string]any) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

func dedupeStrings(items []string, limit int) []string {
	out := make([]string, 0, len(items))
	seen := map[string]bool{}
	for _, item := range items {
		text := strings.TrimSpace(item)
		if text == "" || seen[text] {
			continue
		}
		seen[text] = true
		out = append(out, text)
		if limit > 0 && len(out) >= limit {
			break
		}
	}
	return out
}

func containsString(list []string, target string) bool {
	for _, item := range list {
		if item == target {
			return true
		}
	}
	return false
}

func removeString(list []string, target string) []string {
	out := make([]string, 0, len(list))
	for _, item := range list {
		if item != target {
			out = append(out, item)
		}
	}
	return out
}

func hasProviderID(list []generationProvider, id string) bool {
	for _, p := range list {
		if p.ID == id {
			return true
		}
	}
	return false
}

func hasComfyProviderID(list []comfyProviderConfig, id string) bool {
	for _, p := range list {
		if p.ID == id {
			return true
		}
	}
	return false
}
