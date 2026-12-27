package main

import (
	"crypto/rand"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"math"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
)

func defaultComfyWorkflowLibraryDoc() comfyWorkflowLibraryDoc {
	return comfyWorkflowLibraryDoc{
		Version:          1,
		ActiveWorkflowID: "",
		Workflows:        []comfyWorkflowTemplateDoc{},
	}
}

func (svc *service) loadComfyWorkflowsDocLocked() (comfyWorkflowLibraryDoc, error) {
	raw, err := svc.readShard("comfyWorkflows")
	if err != nil {
		return comfyWorkflowLibraryDoc{}, err
	}
	if raw == nil {
		return defaultComfyWorkflowLibraryDoc(), nil
	}
	encoded, err := json.Marshal(raw)
	if err != nil {
		return comfyWorkflowLibraryDoc{}, err
	}
	doc := defaultComfyWorkflowLibraryDoc()
	if err := json.Unmarshal(encoded, &doc); err != nil {
		return comfyWorkflowLibraryDoc{}, err
	}
	return normalizeComfyWorkflowLibraryDoc(doc), nil
}

func normalizeComfyWorkflowLibraryDoc(doc comfyWorkflowLibraryDoc) comfyWorkflowLibraryDoc {
	doc.Version = 1
	if doc.Workflows == nil {
		doc.Workflows = []comfyWorkflowTemplateDoc{}
	}
	activeValid := false
	for i := range doc.Workflows {
		w := &doc.Workflows[i]
		if strings.TrimSpace(w.ID) == "" {
			w.ID = domainID("cwf")
		}
		if strings.TrimSpace(w.Name) == "" {
			w.Name = "未命名工作流"
		}
		if w.Params == nil {
			w.Params = []comfyParamConfigDoc{}
		}
		if w.Values == nil {
			w.Values = map[string]any{}
		}
		if w.RawWorkflow == nil {
			w.RawWorkflow = map[string]comfyWorkflowNodeDoc{}
		}
		if w.ID == doc.ActiveWorkflowID {
			activeValid = true
		}
	}
	if !activeValid {
		if len(doc.Workflows) > 0 {
			doc.ActiveWorkflowID = doc.Workflows[0].ID
		} else {
			doc.ActiveWorkflowID = ""
		}
	}
	return doc
}

func (svc *service) saveComfyWorkflowsDocLocked(doc comfyWorkflowLibraryDoc) error {
	doc = normalizeComfyWorkflowLibraryDoc(doc)
	return svc.store.write(filepath.Join(svc.dataDir, shardFile("comfyWorkflows")), doc)
}

var commonComfyVisibleInputs = map[string]bool{
	"text": true, "prompt": true, "positive": true, "negative": true,
	"ckpt_name": true, "unet_name": true, "lora_name": true, "vae_name": true,
	"strength_model": true, "strength_clip": true, "steps": true, "cfg": true,
	"seed": true, "noise_seed": true, "sampler_name": true, "scheduler": true,
	"denoise": true, "width": true, "height": true, "batch_size": true,
	"image": true, "filename_prefix": true,
}

var comfyInputLabelMap = map[string]string{
	"text": "提示词文本", "prompt": "提示词", "positive": "正向提示词", "negative": "负向提示词",
	"ckpt_name": "底模 (Checkpoint)", "unet_name": "UNet 模型", "lora_name": "LoRA 模型",
	"vae_name": "VAE 模型", "strength_model": "LoRA 模型权重", "strength_clip": "LoRA CLIP 权重",
	"steps": "采样步数 (Steps)", "cfg": "CFG 引导强度", "seed": "随机种子 (Seed)",
	"noise_seed": "随机种子 (Noise Seed)", "sampler_name": "采样器", "scheduler": "调度器",
	"denoise": "降噪强度 (Denoise)", "width": "图像宽度", "height": "图像高度",
	"batch_size": "单次出图数", "image": "输入图片", "filename_prefix": "保存路径 / 前缀",
}

func isComfyNodeLinkVal(v any) bool {
	arr, ok := v.([]any)
	if !ok || len(arr) != 2 {
		return false
	}
	_, okStr := arr[0].(string)
	_, okNum := arr[1].(float64)
	return okStr && okNum
}

func isCommonComfyParam(nodeType, inputName string) bool {
	lower := strings.ToLower(strings.TrimSpace(inputName))
	if commonComfyVisibleInputs[lower] {
		return true
	}
	return strings.Contains(strings.ToLower(nodeType), "loadimage") && lower == "image"
}

func defaultComfyParamLabel(nodeTitle, nodeType, inputName string) string {
	lower := strings.ToLower(strings.TrimSpace(inputName))
	base, ok := comfyInputLabelMap[lower]
	if !ok {
		base = inputName
	}
	cleanTitle := strings.TrimSpace(nodeTitle)
	if cleanTitle != "" && cleanTitle != nodeType && (lower == "text" || lower == "prompt") {
		return cleanTitle + " · " + base
	}
	return base
}

func parseComfyAPIWorkflow(rawObj map[string]any, fallbackName string, description string) (comfyWorkflowTemplateDoc, error) {
	if len(rawObj) == 0 {
		return comfyWorkflowTemplateDoc{}, newDirectError(errorBadRequest, "工作流 JSON 内容为空")
	}
	_, hasNodes := rawObj["nodes"].([]any)
	_, hasLinks := rawObj["links"].([]any)
	if hasNodes && hasLinks {
		return comfyWorkflowTemplateDoc{}, newDirectError(errorBadRequest, "检测到这是 ComfyUI 画布格式（非 API 格式），请在 ComfyUI 菜单选择「导出 (API)」后重新导入")
	}

	nodeIDs := sortedComfyNodeIDs(rawObj)
	rawWorkflow := map[string]comfyWorkflowNodeDoc{}
	params := []comfyParamConfigDoc{}
	values := map[string]any{}
	order := 0

	for _, nodeID := range nodeIDs {
		nodeMap, ok := rawObj[nodeID].(map[string]any)
		if !ok {
			continue
		}
		classType := strings.TrimSpace(asString(nodeMap["class_type"]))
		if classType == "" {
			continue
		}
		inputs := cloneMap(nodeMap["inputs"])
		nodeTitle := classType
		var meta *comfyNodeMeta
		if rawMeta, ok := nodeMap["_meta"].(map[string]any); ok {
			if title := strings.TrimSpace(asString(rawMeta["title"])); title != "" {
				nodeTitle = title
				meta = &comfyNodeMeta{Title: title}
			}
		}
		rawWorkflow[nodeID] = comfyWorkflowNodeDoc{ClassType: classType, Inputs: inputs, Meta: meta}

		inputNames := sortedMapKeys(inputs)
		for _, inputName := range inputNames {
			val := inputs[inputName]
			if isComfyNodeLinkVal(val) {
				continue
			}
			if _, isMap := val.(map[string]any); isMap {
				continue
			}
			if _, isSlice := val.([]any); isSlice {
				continue
			}
			key := nodeID + "." + inputName
			params = append(params, comfyParamConfigDoc{
				Key:       key,
				NodeID:    nodeID,
				InputName: inputName,
				NodeType:  classType,
				NodeTitle: nodeTitle,
				Label:     defaultComfyParamLabel(nodeTitle, classType, inputName),
				Visible:   isCommonComfyParam(classType, inputName),
				Order:     order,
			})
			values[key] = val
			order++
		}
	}

	if len(rawWorkflow) == 0 {
		return comfyWorkflowTemplateDoc{}, newDirectError(errorBadRequest, "未在 JSON 中找到有效的 ComfyUI API 节点（需要包含 class_type 字段）")
	}
	ensureSomeVisibleComfyParams(params)

	name := strings.TrimSuffix(strings.TrimSpace(fallbackName), ".json")
	if name == "" {
		name = "未命名工作流"
	}
	desc := strings.TrimSpace(description)
	if desc == "" {
		desc = fmt.Sprintf("共 %d 个节点 · %d 个可调参数", len(rawWorkflow), len(params))
	}
	return comfyWorkflowTemplateDoc{
		ID:          domainID("cwf"),
		Name:        name,
		Description: desc,
		RawWorkflow: rawWorkflow,
		Params:      params,
		Values:      values,
		UpdatedAt:   nowMs(),
	}, nil
}

func sortedComfyNodeIDs(rawObj map[string]any) []string {
	ids := make([]string, 0, len(rawObj))
	for k := range rawObj {
		ids = append(ids, k)
	}
	sort.Slice(ids, func(i, j int) bool {
		ni, errI := strconv.Atoi(ids[i])
		nj, errJ := strconv.Atoi(ids[j])
		if errI == nil && errJ == nil {
			return ni < nj
		}
		return ids[i] < ids[j]
	})
	return ids
}

func ensureSomeVisibleComfyParams(params []comfyParamConfigDoc) {
	for _, p := range params {
		if p.Visible {
			return
		}
	}
	limit := len(params)
	if limit > 12 {
		limit = 12
	}
	for i := 0; i < limit; i++ {
		params[i].Visible = true
	}
}

func buildComfyPromptPayloadFromTemplate(tpl comfyWorkflowTemplateDoc, overrides map[string]any) (map[string]any, string) {
	mergedValues := make(map[string]any, len(tpl.Values)+len(overrides))
	for k, v := range tpl.Values {
		mergedValues[k] = v
	}
	for k, v := range overrides {
		mergedValues[k] = v
	}

	encoded, _ := json.Marshal(tpl.RawWorkflow)
	var cloned map[string]any
	_ = json.Unmarshal(encoded, &cloned)
	if cloned == nil {
		cloned = map[string]any{}
	}

	for _, param := range tpl.Params {
		val, exists := mergedValues[param.Key]
		if !exists {
			continue
		}
		nodeMap, ok := cloned[param.NodeID].(map[string]any)
		if !ok {
			continue
		}
		inputs, ok := nodeMap["inputs"].(map[string]any)
		if !ok {
			continue
		}
		inputs[param.InputName] = coerceComfyInputValue(param, val)
	}

	summary := tpl.Name
	for _, param := range tpl.Params {
		lower := strings.ToLower(param.InputName)
		if lower == "text" || lower == "prompt" || lower == "positive" {
			if text := strings.TrimSpace(asString(mergedValues[param.Key])); text != "" {
				if len([]rune(text)) > 200 {
					summary = string([]rune(text)[:200])
				} else {
					summary = text
				}
				break
			}
		}
	}
	return cloned, summary
}

func coerceComfyInputValue(param comfyParamConfigDoc, val any) any {
	lower := strings.ToLower(param.InputName)
	isSeed := lower == "seed" || lower == "noise_seed" || strings.HasSuffix(lower, "_seed")
	if isSeed {
		if n, ok := asFloat64(val); ok && n < 0 {
			return randomComfySeedInt()
		}
	}
	return val
}

func randomComfySeedInt() int64 {
	var buf [8]byte
	_, _ = rand.Read(buf[:])
	val := binary.LittleEndian.Uint64(buf[:]) & ((1 << 50) - 1)
	if val == 0 {
		val = 1
	}
	return int64(val)
}

func asFloat64(v any) (float64, bool) {
	switch n := v.(type) {
	case float64:
		return n, !math.IsNaN(n) && !math.IsInf(n, 0)
	case int:
		return float64(n), true
	case int64:
		return float64(n), true
	case json.Number:
		f, err := n.Float64()
		return f, err == nil
	case string:
		f, err := strconv.ParseFloat(strings.TrimSpace(n), 64)
		return f, err == nil
	default:
		return 0, false
	}
}
