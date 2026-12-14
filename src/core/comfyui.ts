import { id } from './utils'

export const COMFY_WORKFLOW_LIBRARY_VERSION = 1

export type ComfyWorkflowNode = {
  class_type: string
  inputs: Record<string, unknown>
  _meta?: { title?: string }
}

export type ComfyParamConfig = {
  key: string
  nodeId: string
  inputName: string
  nodeType: string
  nodeTitle: string
  label: string
  visible: boolean
  order: number
}

export type ComfyWorkflowTemplate = {
  id: string
  name: string
  description: string
  rawWorkflow: Record<string, ComfyWorkflowNode>
  params: ComfyParamConfig[]
  values: Record<string, unknown>
  updatedAt: number
}

export type ComfyWorkflowLibraryV1 = {
  version: number
  activeWorkflowId: string
  workflows: ComfyWorkflowTemplate[]
}

export type ComfyFieldKind = 'select' | 'image' | 'boolean' | 'integer' | 'float' | 'multiline' | 'text'

export type ComfyFieldSchema = {
  kind: ComfyFieldKind
  options: string[]
  min?: number
  max?: number
  step?: number
  isSeed: boolean
  fromLiveSchema: boolean
}

export type ComfyPingResult = {
  ok: boolean
  latencyMs: number
  comfyVersion?: string
  deviceName?: string
  vramTotalBytes?: number
  vramFreeBytes?: number
  queueRemaining: number
  message?: string
}

export type ComfyObjectInfoResult = {
  objectInfo: Record<string, unknown>
  totalNodeTypes: number
}

export type ComfyUploadImageInput = {
  key: string
  nodeId: string
  inputName: string
  name: string
  dataUrl: string
}

const COMMON_VISIBLE_INPUTS = new Set([
  'text',
  'prompt',
  'positive',
  'negative',
  'ckpt_name',
  'unet_name',
  'lora_name',
  'vae_name',
  'strength_model',
  'strength_clip',
  'steps',
  'cfg',
  'seed',
  'noise_seed',
  'sampler_name',
  'scheduler',
  'denoise',
  'width',
  'height',
  'batch_size',
  'image',
  'filename_prefix',
])

const INPUT_LABEL_MAP: Record<string, string> = {
  text: '提示词文本',
  prompt: '提示词',
  positive: '正向提示词',
  negative: '负向提示词',
  ckpt_name: '底模 (Checkpoint)',
  unet_name: 'UNet 模型',
  lora_name: 'LoRA 模型',
  vae_name: 'VAE 模型',
  strength_model: 'LoRA 模型权重',
  strength_clip: 'LoRA CLIP 权重',
  steps: '采样步数 (Steps)',
  cfg: 'CFG 引导强度',
  seed: '随机种子 (Seed)',
  noise_seed: '随机种子 (Noise Seed)',
  sampler_name: '采样器',
  scheduler: '调度器',
  denoise: '降噪强度 (Denoise)',
  width: '图像宽度',
  height: '图像高度',
  batch_size: '单次出图数',
  image: '输入图片',
  filename_prefix: '保存路径 / 前缀',
}

export function isComfyNodeLink(value: unknown): boolean {
  return Array.isArray(value) && value.length === 2 && typeof value[0] === 'string' && typeof value[1] === 'number'
}

export function isCommonComfyParam(nodeType: string, inputName: string): boolean {
  const lower = String(inputName || '').trim().toLowerCase()
  if (COMMON_VISIBLE_INPUTS.has(lower)) return true
  if (nodeType.toLowerCase().includes('loadimage') && lower === 'image') return true
  return false
}

export function defaultComfyParamLabel(nodeTitle: string, nodeType: string, inputName: string): string {
  const lower = String(inputName || '').trim().toLowerCase()
  const baseLabel = INPUT_LABEL_MAP[lower] || inputName
  const cleanTitle = String(nodeTitle || '').trim()
  if (cleanTitle && cleanTitle !== nodeType && (lower === 'text' || lower === 'prompt')) {
    return `${cleanTitle} · ${baseLabel}`
  }
  return baseLabel
}

export function extractWorkflowNodeTypes(rawWorkflow: Record<string, ComfyWorkflowNode> | null | undefined): string[] {
  if (!rawWorkflow || typeof rawWorkflow !== 'object') return []
  const set = new Set<string>()
  for (const node of Object.values(rawWorkflow)) {
    const ct = String(node?.class_type || '').trim()
    if (ct) set.add(ct)
  }
  return Array.from(set).sort()
}

export function parseComfyApiWorkflow(rawInput: string | Record<string, unknown>, fallbackName = '未命名工作流'): ComfyWorkflowTemplate {
  let parsed: unknown = rawInput
  if (typeof rawInput === 'string') {
    const trimmed = rawInput.trim()
    if (!trimmed) throw new Error('工作流 JSON 内容为空')
    try {
      parsed = JSON.parse(trimmed)
    } catch {
      throw new Error('工作流 JSON 解析失败，请检查文件内容是否完整')
    }
  }
  if (!parsed || typeof parsed !== 'object' || Array.isArray(parsed)) {
    throw new Error('工作流格式无效：根对象必须为节点字典')
  }
  const obj = parsed as Record<string, unknown>
  if (Array.isArray(obj.nodes) && Array.isArray(obj.links)) {
    throw new Error('检测到这是 ComfyUI 画布格式（非 API 格式）。请在 ComfyUI 菜单选择「导出 (API)」后重新导入。')
  }

  const rawWorkflow: Record<string, ComfyWorkflowNode> = {}
  const params: ComfyParamConfig[] = []
  const values: Record<string, unknown> = {}

  const nodeIds = Object.keys(obj).sort((a, b) => {
    const na = Number(a)
    const nb = Number(b)
    if (Number.isFinite(na) && Number.isFinite(nb)) return na - nb
    return a.localeCompare(b)
  })

  let order = 0
  for (const nodeId of nodeIds) {
    const entry = obj[nodeId]
    if (!entry || typeof entry !== 'object' || Array.isArray(entry)) continue
    const nodeRec = entry as Record<string, unknown>
    const classType = String(nodeRec.class_type || '').trim()
    if (!classType) continue
    const inputsRaw = nodeRec.inputs && typeof nodeRec.inputs === 'object' && !Array.isArray(nodeRec.inputs)
      ? (nodeRec.inputs as Record<string, unknown>)
      : {}
    const meta = nodeRec._meta && typeof nodeRec._meta === 'object' ? (nodeRec._meta as { title?: string }) : undefined
    const nodeTitle = String(meta?.title || classType).trim()

    const clonedInputs: Record<string, unknown> = JSON.parse(JSON.stringify(inputsRaw))
    rawWorkflow[nodeId] = {
      class_type: classType,
      inputs: clonedInputs,
      ...(meta?.title ? { _meta: { title: String(meta.title) } } : {}),
    }

    for (const [inputName, val] of Object.entries(clonedInputs)) {
      if (isComfyNodeLink(val)) continue
      if (val !== null && typeof val === 'object') continue
      const key = `${nodeId}.${inputName}`
      params.push({
        key,
        nodeId,
        inputName,
        nodeType: classType,
        nodeTitle,
        label: defaultComfyParamLabel(nodeTitle, classType, inputName),
        visible: isCommonComfyParam(classType, inputName),
        order,
      })
      values[key] = val
      order += 1
    }
  }

  if (Object.keys(rawWorkflow).length === 0) {
    throw new Error('未在 JSON 中找到有效的 ComfyUI API 节点（需要包含 class_type 字段）')
  }

  // If smart heuristic hid everything, expose the first 12 params so the dashboard is immediately useful.
  if (params.length > 0 && !params.some((p) => p.visible)) {
    for (let i = 0; i < Math.min(12, params.length); i++) {
      params[i].visible = true
    }
  }

  const cleanName = String(fallbackName || '').replace(/\.json$/i, '').trim() || '未命名工作流'
  return {
    id: id('cwf'),
    name: cleanName,
    description: `共 ${Object.keys(rawWorkflow).length} 个节点 · ${params.length} 个可调参数`,
    rawWorkflow,
    params,
    values,
    updatedAt: Date.now(),
  }
}

function lookupRawInputSpec(objectInfo: Record<string, unknown> | null | undefined, nodeType: string, inputName: string): unknown {
  if (!objectInfo || typeof objectInfo !== 'object') return null
  const nodeSchema = objectInfo[nodeType] as Record<string, unknown> | undefined
  if (!nodeSchema || typeof nodeSchema !== 'object') return null
  const inputSection = nodeSchema.input as Record<string, Record<string, unknown>> | undefined
  if (!inputSection || typeof inputSection !== 'object') return null
  return inputSection.required?.[inputName] ?? inputSection.optional?.[inputName] ?? null
}

function parseComboOptions(typeToken: unknown, configObj: Record<string, unknown>): string[] | null {
  if (Array.isArray(typeToken)) {
    return typeToken.map((item) => String(item ?? '')).filter((s) => s.length > 0)
  }
  if (typeToken === 'COMBO' && Array.isArray(configObj.options)) {
    return (configObj.options as unknown[]).map((item) => String(item ?? '')).filter((s) => s.length > 0)
  }
  return null
}

function resolveNumericBound(raw: unknown): number | undefined {
  const n = Number(raw)
  return Number.isFinite(n) ? n : undefined
}

export function resolveComfyFieldSchema(
  param: ComfyParamConfig,
  currentValue: unknown,
  objectInfo?: Record<string, unknown> | null,
): ComfyFieldSchema {
  const lowerInput = param.inputName.toLowerCase()
  const lowerType = param.nodeType.toLowerCase()
  const isSeed = lowerInput === 'seed' || lowerInput === 'noise_seed' || lowerInput.endsWith('_seed')
  const rawSpec = lookupRawInputSpec(objectInfo, param.nodeType, param.inputName)

  if (Array.isArray(rawSpec) && rawSpec.length > 0) {
    const typeToken = rawSpec[0]
    const cfg = (rawSpec[1] && typeof rawSpec[1] === 'object' ? rawSpec[1] : {}) as Record<string, unknown>

    if (cfg.image_upload === true || (lowerType.includes('loadimage') && lowerInput === 'image')) {
      const opts = parseComboOptions(typeToken, cfg) || []
      return { kind: 'image', options: opts, isSeed: false, fromLiveSchema: true }
    }

    const comboOpts = parseComboOptions(typeToken, cfg)
    if (comboOpts) {
      return { kind: 'select', options: comboOpts, isSeed: false, fromLiveSchema: true }
    }

    const kindToken = String(typeToken || '').toUpperCase()
    if (kindToken === 'BOOLEAN') {
      return { kind: 'boolean', options: [], isSeed: false, fromLiveSchema: true }
    }
    if (kindToken === 'INT') {
      return {
        kind: 'integer',
        options: [],
        min: resolveNumericBound(cfg.min),
        max: resolveNumericBound(cfg.max),
        step: resolveNumericBound(cfg.step) ?? 1,
        isSeed,
        fromLiveSchema: true,
      }
    }
    if (kindToken === 'FLOAT') {
      return {
        kind: 'float',
        options: [],
        min: resolveNumericBound(cfg.min),
        max: resolveNumericBound(cfg.max),
        step: resolveNumericBound(cfg.step) ?? 0.05,
        isSeed: false,
        fromLiveSchema: true,
      }
    }
    if (kindToken === 'STRING') {
      const multiline = cfg.multiline === true || lowerInput === 'text' || lowerInput.includes('prompt')
      return { kind: multiline ? 'multiline' : 'text', options: [], isSeed: false, fromLiveSchema: true }
    }
  }

  // Fallback heuristics when ComfyUI server is offline / schema not yet synced
  if (lowerType.includes('loadimage') && lowerInput === 'image') {
    return { kind: 'image', options: [], isSeed: false, fromLiveSchema: false }
  }
  if (typeof currentValue === 'boolean') {
    return { kind: 'boolean', options: [], isSeed: false, fromLiveSchema: false }
  }
  if (typeof currentValue === 'number') {
    const isInt = Number.isInteger(currentValue) && lowerInput !== 'cfg' && lowerInput !== 'denoise' && !lowerInput.includes('strength')
    return { kind: isInt ? 'integer' : 'float', options: [], step: isInt ? 1 : 0.05, isSeed, fromLiveSchema: false }
  }
  const textVal = String(currentValue ?? '')
  const multiline = lowerInput === 'text' || lowerInput.includes('prompt') || textVal.includes('\n') || textVal.length > 60
  return { kind: multiline ? 'multiline' : 'text', options: [], isSeed: false, fromLiveSchema: false }
}

export function randomComfySeed(): number {
  return Math.floor(Math.random() * 900719925474099) + 1
}

export function buildComfyPromptPayload(
  template: ComfyWorkflowTemplate,
  overrides: Record<string, unknown>,
  objectInfo?: Record<string, unknown> | null,
  seedGenerator: () => number = randomComfySeed,
): Record<string, ComfyWorkflowNode> {
  // Always deep-clone so template.rawWorkflow is strictly immutable across runs.
  const cloned: Record<string, ComfyWorkflowNode> = JSON.parse(JSON.stringify(template.rawWorkflow || {}))
  for (const param of template.params) {
    const node = cloned[param.nodeId]
    if (!node || !node.inputs) continue
    if (!(param.key in overrides)) continue
    const rawVal = overrides[param.key]
    if (rawVal === undefined) continue
    const schema = resolveComfyFieldSchema(param, node.inputs[param.inputName], objectInfo)
    if (schema.kind === 'integer') {
      const n = Number(rawVal)
      if (Number.isFinite(n)) {
        node.inputs[param.inputName] = schema.isSeed && n < 0 ? seedGenerator() : Math.trunc(n)
      }
      continue
    }
    if (schema.kind === 'float') {
      const n = Number(rawVal)
      if (Number.isFinite(n)) node.inputs[param.inputName] = n
      continue
    }
    if (schema.kind === 'boolean') {
      node.inputs[param.inputName] = Boolean(rawVal)
      continue
    }
    node.inputs[param.inputName] = rawVal
  }
  return cloned
}

export function extractComfyPromptSummary(template: ComfyWorkflowTemplate, overrides: Record<string, unknown>): string {
  for (const param of template.params) {
    if (!param.visible) continue
    const lower = param.inputName.toLowerCase()
    if (lower === 'text' || lower === 'prompt' || lower === 'positive') {
      const val = String(overrides[param.key] ?? template.values[param.key] ?? '').trim()
      if (val) return val.slice(0, 200)
    }
  }
  return template.name || 'ComfyUI 工作流生成'
}

export function defaultComfyWorkflowLibrary(): ComfyWorkflowLibraryV1 {
  return {
    version: COMFY_WORKFLOW_LIBRARY_VERSION,
    activeWorkflowId: '',
    workflows: [],
  }
}

export function normalizeComfyWorkflowLibrary(raw: unknown): ComfyWorkflowLibraryV1 {
  const out = defaultComfyWorkflowLibrary()
  if (!raw || typeof raw !== 'object') return out
  const v = raw as Record<string, unknown>
  const rawList = Array.isArray(v.workflows) ? v.workflows : []
  const seen = new Set<string>()

  for (const item of rawList) {
    if (!item || typeof item !== 'object') continue
    const rec = item as Record<string, unknown>
    if (!rec.rawWorkflow || typeof rec.rawWorkflow !== 'object' || Array.isArray(rec.rawWorkflow)) continue
    const wid = String(rec.id || '').trim() || id('cwf')
    if (seen.has(wid)) continue
    seen.add(wid)

    const rawWorkflow = JSON.parse(JSON.stringify(rec.rawWorkflow)) as Record<string, ComfyWorkflowNode>
    const rawParams = Array.isArray(rec.params) ? rec.params : []
    const params: ComfyParamConfig[] = rawParams
      .map((p, idx) => {
        if (!p || typeof p !== 'object') return null
        const pr = p as Record<string, unknown>
        const nodeId = String(pr.nodeId || '').trim()
        const inputName = String(pr.inputName || '').trim()
        if (!nodeId || !inputName) return null
        return {
          key: String(pr.key || `${nodeId}.${inputName}`),
          nodeId,
          inputName,
          nodeType: String(pr.nodeType || ''),
          nodeTitle: String(pr.nodeTitle || ''),
          label: String(pr.label || inputName).trim() || inputName,
          visible: Boolean(pr.visible),
          order: Number.isFinite(Number(pr.order)) ? Number(pr.order) : idx,
        }
      })
      .filter((x): x is ComfyParamConfig => x !== null)

    const values = rec.values && typeof rec.values === 'object' && !Array.isArray(rec.values)
      ? (JSON.parse(JSON.stringify(rec.values)) as Record<string, unknown>)
      : {}
    const updatedAt = Number(rec.updatedAt)

    out.workflows.push({
      id: wid,
      name: String(rec.name || '未命名工作流').trim() || '未命名工作流',
      description: String(rec.description || ''),
      rawWorkflow,
      params,
      values,
      updatedAt: Number.isFinite(updatedAt) && updatedAt > 0 ? updatedAt : Date.now(),
    })
  }

  const activeId = String(v.activeWorkflowId || '').trim()
  out.activeWorkflowId = out.workflows.some((w) => w.id === activeId)
    ? activeId
    : (out.workflows[0]?.id || '')
  return out
}
