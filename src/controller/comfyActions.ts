import {
  defaultComfyProvider,
  normalizeComfyProvider,
  normalizeRequestTimeoutSec,
  normalizeSettings,
  type AiDrawComfyProvider,
  type UiMode,
} from '../core/schema'
import {
  buildComfyPromptPayload,
  extractComfyPromptSummary,
  extractWorkflowNodeTypes,
  normalizeComfyWorkflowLibrary,
  parseComfyApiWorkflow,
  type ComfyParamConfig,
  type ComfyPingResult,
  type ComfyUploadImageInput,
} from '../core/comfyui'
import { isHttpBaseUrl } from '../core/utils'
import { formatAiDrawError } from '../core/errorFormat'
import {
  activeComfyProvider,
  createDuplicateComfyProviderName,
  moveArrayItemRelative,
  readFileAsDataUrl,
} from './controllerHelpers'
import type { AiDrawTaskItem, ControllerCoreContext, SortDropPosition } from './controllerTypes'

export type ComfyActionsDeps = {
  upsertTask: (item: Partial<AiDrawTaskItem> & { id: string }) => boolean
  recordTaskHistoryStart: (input: {
    taskId: string
    prompt: string
    mode: UiMode
    requestAt?: number
    providerId?: string
    providerName?: string
    model?: string
  }) => Promise<void>
  recordTaskCreationFailure: (input: {
    id: string
    prompt: string
    mode: UiMode
    requestAt?: number
    providerId?: string
    providerName?: string
    model?: string
    failureReason: string
  }) => Promise<void>
  pollTasks: () => Promise<void>
}

export function createComfyActions(ctx: ControllerCoreContext, deps: ComfyActionsDeps) {
  const { gateway, state, notify, saveSettings } = ctx
  const { host, comfyWorkflowsStore, comfyui, referenceImages, generation } = gateway

  async function saveComfyWorkflows() {
    if (!comfyWorkflowsStore) return
    await comfyWorkflowsStore.write(state.comfy.workflows).catch(() => {})
  }

  async function loadComfyWorkflows() {
    if (!comfyWorkflowsStore) return
    state.comfy.workflowsLoading = true
    notify()
    try {
      const raw = await comfyWorkflowsStore.read().catch(() => null)
      state.comfy.workflows = normalizeComfyWorkflowLibrary(raw)
    } finally {
      state.comfy.workflowsLoading = false
      notify()
    }
  }

  function getActiveComfyWorkflow() {
    const lib = state.comfy.workflows
    return lib.workflows.find((w) => w.id === lib.activeWorkflowId) || lib.workflows[0] || null
  }

  async function setActiveComfyProviderId(providerId: string) {
    if (!state.data) return
    const pid = String(providerId || '').trim()
    if (!pid || !state.data.comfyProviders.some((x) => x.id === pid)) return
    state.data.activeComfyProviderId = pid
    await saveSettings().catch(() => {})
    notify()
  }

  async function addComfyProvider(preset?: Partial<AiDrawComfyProvider>) {
    if (!state.data) return
    const p = defaultComfyProvider(preset)
    state.data.comfyProviders.unshift(p)
    state.data.activeComfyProviderId = p.id
    await saveSettings().catch(() => {})
    notify()
  }

  async function duplicateComfyProvider(providerId: string, next?: Partial<AiDrawComfyProvider>) {
    if (!state.data) return
    const pid = String(providerId || '').trim()
    const sourceIndex = state.data.comfyProviders.findIndex((x) => x.id === pid)
    if (sourceIndex < 0) return
    const source = state.data.comfyProviders[sourceIndex]
    const dup = normalizeComfyProvider({
      ...source,
      ...(next || {}),
      id: defaultComfyProvider().id,
      name: createDuplicateComfyProviderName(state.data.comfyProviders, String(next?.name || source.name || 'ComfyUI 供应商')),
    })
    const list = state.data.comfyProviders.slice()
    list.splice(sourceIndex + 1, 0, dup)
    state.data.comfyProviders = list
    state.data.activeComfyProviderId = dup.id
    await saveSettings().catch(() => {})
    notify()
  }

  async function deleteComfyProvider(providerId: string) {
    if (!state.data) return
    if (state.data.comfyProviders.length <= 1) {
      host.toast('至少保留一个 ComfyUI 供应商')
      return
    }
    const pid = String(providerId || '').trim()
    state.data.comfyProviders = state.data.comfyProviders.filter((x) => x.id !== pid)
    if (!state.data.comfyProviders.some((x) => x.id === state.data!.activeComfyProviderId)) {
      state.data.activeComfyProviderId = state.data.comfyProviders[0].id
    }
    await saveSettings().catch(() => {})
    notify()
  }

  async function moveComfyProvider(providerId: string, targetProviderId: string, position: SortDropPosition) {
    if (!state.data) return
    const next = moveArrayItemRelative(state.data.comfyProviders, (item) => item.id, providerId, targetProviderId, position)
    if (next === state.data.comfyProviders) return
    state.data.comfyProviders = next
    await saveSettings().catch(() => {})
    notify()
  }

  async function saveComfyProvider(providerId: string, next: Partial<AiDrawComfyProvider>) {
    if (!state.data) return
    const pid = String(providerId || '').trim()
    const current = state.data.comfyProviders.find((x) => x.id === pid)
    if (!current) return
    const updated = normalizeComfyProvider({ ...current, ...next, id: pid })
    state.data = normalizeSettings({
      ...state.data,
      comfyProviders: state.data.comfyProviders.map((x) => (x.id === pid ? updated : x)),
    })
    await saveSettings()
    notify()
  }

  async function pingComfyProvider(providerOverride?: AiDrawComfyProvider): Promise<ComfyPingResult | null> {
    if (!comfyui) {
      host.toast('当前宿主不支持 ComfyUI 连通测试')
      return null
    }
    const target = providerOverride ? normalizeComfyProvider(providerOverride) : activeComfyProvider(state.data)
    if (!target) {
      host.toast('请先配置 ComfyUI 供应商')
      return null
    }
    const key = target.id
    state.comfy.pingByProviderId = {
      ...state.comfy.pingByProviderId,
      [key]: { checking: true, result: state.comfy.pingByProviderId[key]?.result || null, error: '' },
    }
    notify()
    try {
      const result = await comfyui.ping(target)
      state.comfy.pingByProviderId = {
        ...state.comfy.pingByProviderId,
        [key]: { checking: false, result, error: result.ok ? '' : (result.message || '连接失败') },
      }
      notify()
      return result
    } catch (e: any) {
      const msg = String(e?.message || e || '测活失败')
      state.comfy.pingByProviderId = {
        ...state.comfy.pingByProviderId,
        [key]: { checking: false, result: null, error: msg },
      }
      notify()
      return null
    }
  }

  async function syncComfyObjectInfo(providerOverride?: AiDrawComfyProvider) {
    if (!comfyui) {
      host.toast('当前宿主不支持同步 ComfyUI 节点说明书')
      return
    }
    const target = providerOverride ? normalizeComfyProvider(providerOverride) : activeComfyProvider(state.data)
    if (!target) {
      host.toast('请先选择 ComfyUI 供应商')
      return
    }
    const wf = getActiveComfyWorkflow()
    const nodeTypes = wf ? extractWorkflowNodeTypes(wf.rawWorkflow) : []
    const key = target.id
    const prev = state.comfy.objectInfoByProviderId[key]
    state.comfy.objectInfoByProviderId = {
      ...state.comfy.objectInfoByProviderId,
      [key]: { loading: true, data: prev?.data || {}, totalNodeTypes: prev?.totalNodeTypes || 0, error: '' },
    }
    notify()
    try {
      const [pingRes, objRes] = await Promise.all([
        comfyui.ping(target).catch(() => null),
        comfyui.objectInfo(target, nodeTypes),
      ])
      if (pingRes) {
        state.comfy.pingByProviderId = {
          ...state.comfy.pingByProviderId,
          [key]: { checking: false, result: pingRes, error: pingRes.ok ? '' : (pingRes.message || '') },
        }
      }
      state.comfy.objectInfoByProviderId = {
        ...state.comfy.objectInfoByProviderId,
        [key]: {
          loading: false,
          data: { ...(prev?.data || {}), ...(objRes.objectInfo || {}) },
          totalNodeTypes: Number(objRes.totalNodeTypes || 0),
          error: '',
        },
      }
      host.toast(`已同步节点说明书（服务端共 ${objRes.totalNodeTypes || 0} 种节点）`)
      notify()
    } catch (e: any) {
      const msg = String(e?.message || e || '同步节点说明书失败')
      state.comfy.objectInfoByProviderId = {
        ...state.comfy.objectInfoByProviderId,
        [key]: { loading: false, data: prev?.data || {}, totalNodeTypes: prev?.totalNodeTypes || 0, error: msg },
      }
      host.toast(msg)
      notify()
    }
  }

  async function importComfyWorkflow(rawText: string, name?: string) {
    const tpl = parseComfyApiWorkflow(rawText, name)
    state.comfy.workflows = {
      ...state.comfy.workflows,
      activeWorkflowId: tpl.id,
      workflows: [tpl, ...state.comfy.workflows.workflows],
    }
    state.comfy.uploadImagesByKey = {}
    await saveComfyWorkflows()
    host.toast(`已导入工作流「${tpl.name}」（识别 ${tpl.params.length} 个可调参数）`)
    notify()
    // Best-effort live schema sync if a provider is configured
    const activeProv = activeComfyProvider(state.data)
    if (activeProv && comfyui) {
      void syncComfyObjectInfo(activeProv)
    }
  }

  async function setActiveComfyWorkflowId(workflowId: string) {
    const wid = String(workflowId || '').trim()
    if (!state.comfy.workflows.workflows.some((w) => w.id === wid)) return
    state.comfy.workflows = { ...state.comfy.workflows, activeWorkflowId: wid }
    state.comfy.uploadImagesByKey = {}
    await saveComfyWorkflows()
    notify()
  }

  async function renameComfyWorkflow(workflowId: string, name: string) {
    const clean = String(name || '').trim()
    if (!clean) return
    state.comfy.workflows = {
      ...state.comfy.workflows,
      workflows: state.comfy.workflows.workflows.map((w) => (w.id === workflowId ? { ...w, name: clean, updatedAt: Date.now() } : w)),
    }
    await saveComfyWorkflows()
    notify()
  }

  async function deleteComfyWorkflow(workflowId: string) {
    const nextList = state.comfy.workflows.workflows.filter((w) => w.id !== workflowId)
    const nextActive = nextList.some((w) => w.id === state.comfy.workflows.activeWorkflowId)
      ? state.comfy.workflows.activeWorkflowId
      : (nextList[0]?.id || '')
    state.comfy.workflows = { ...state.comfy.workflows, activeWorkflowId: nextActive, workflows: nextList }
    state.comfy.uploadImagesByKey = {}
    await saveComfyWorkflows()
    host.toast('已删除工作流模板')
    notify()
  }

  async function updateComfyParams(workflowId: string, params: ComfyParamConfig[]) {
    state.comfy.workflows = {
      ...state.comfy.workflows,
      workflows: state.comfy.workflows.workflows.map((w) => (w.id === workflowId ? { ...w, params, updatedAt: Date.now() } : w)),
    }
    await saveComfyWorkflows()
    notify()
  }

  function setComfyParamValue(key: string, value: unknown) {
    const wf = getActiveComfyWorkflow()
    if (!wf) return
    wf.values = { ...wf.values, [key]: value }
    notify()
  }

  async function resetComfyParamValues() {
    const wf = getActiveComfyWorkflow()
    if (!wf) return
    const restored: Record<string, unknown> = {}
    for (const param of wf.params) {
      const node = wf.rawWorkflow[param.nodeId]
      if (node && node.inputs && param.inputName in node.inputs) {
        restored[param.key] = node.inputs[param.inputName]
      }
    }
    wf.values = restored
    state.comfy.uploadImagesByKey = {}
    await saveComfyWorkflows()
    host.toast('已恢复为模板默认参数')
    notify()
  }

  function setComfyPreserveSubfolder(enabled: boolean) {
    state.comfy.preserveSubfolder = Boolean(enabled)
    notify()
  }

  async function pickComfyImageInput(key: string) {
    const picked = await referenceImages.pick(1).catch(() => [])
    const first = Array.isArray(picked) ? picked[0] : null
    if (!first?.dataUrl) return
    state.comfy.uploadImagesByKey = {
      ...state.comfy.uploadImagesByKey,
      [key]: { name: first.name || 'input.png', dataUrl: first.dataUrl },
    }
    notify()
  }

  async function setComfyImageInputFromRefLibrary(key: string, path: string) {
    const dataUrl = await referenceImages.read(path).catch(() => '')
    if (!dataUrl) {
      host.toast('读取参考图失败')
      return
    }
    const name = path.split(/[\\/]/).pop() || 'ref.png'
    state.comfy.uploadImagesByKey = {
      ...state.comfy.uploadImagesByKey,
      [key]: { name, dataUrl },
    }
    notify()
  }

  async function setComfyImageInputFromFile(key: string, file: File) {
    const dataUrl = await readFileAsDataUrl(file)
    if (!dataUrl) return
    state.comfy.uploadImagesByKey = {
      ...state.comfy.uploadImagesByKey,
      [key]: { name: file.name || 'input.png', dataUrl },
    }
    notify()
  }

  function clearComfyImageInput(key: string) {
    const next = { ...state.comfy.uploadImagesByKey }
    delete next[key]
    state.comfy.uploadImagesByKey = next
    notify()
  }

  async function generateComfy() {
    if (state.submitting) return
    if (!generation.createComfy) {
      state.error = '当前后端暂不支持 ComfyUI 生成任务'
      notify()
      return
    }
    const prov = activeComfyProvider(state.data)
    if (!prov || !isHttpBaseUrl(prov.baseUrl)) {
      state.error = '请先在「设置 → ComfyUI 供应商」中配置有效的 ComfyUI 服务地址'
      notify()
      return
    }
    const wf = getActiveComfyWorkflow()
    if (!wf) {
      state.error = '请先导入一个 ComfyUI 工作流模板（API 格式 JSON）'
      notify()
      return
    }

    state.submitting = true
    state.error = ''
    notify()

    const objInfo = state.comfy.objectInfoByProviderId[prov.id]?.data || null
    const promptPayload = buildComfyPromptPayload(wf, wf.values, objInfo)
    const promptSummary = extractComfyPromptSummary(wf, wf.values)
    const uploadImages: ComfyUploadImageInput[] = []
    for (const param of wf.params) {
      const staged = state.comfy.uploadImagesByKey[param.key]
      if (staged?.dataUrl) {
        uploadImages.push({
          key: param.key,
          nodeId: param.nodeId,
          inputName: param.inputName,
          name: staged.name,
          dataUrl: staged.dataUrl,
        })
      }
    }

    // Persist latest dashboard overrides cleanly without ever touching wf.rawWorkflow
    await saveComfyWorkflows()

    try {
      const created = await generation.createComfy({
        provider: prov,
        workflowName: wf.name,
        promptSummary,
        promptPayload,
        uploadImages,
        autoSave: !(state.data && state.data.autoSave === false),
        preserveSubfolder: state.comfy.preserveSubfolder,
        debugMode: !!(state.data && state.data.debugMode),
        requestTimeoutSec: normalizeRequestTimeoutSec(state.data?.requestTimeoutSec),
      })
      const tid = String(created?.id || '').trim()
      if (tid) {
        deps.upsertTask({ id: tid, status: String(created.status || 'pending'), prompt: promptSummary, at: created.createdAt || Date.now() })
        state.comfy.liveProgress = { taskId: tid, message: '已提交，等待 ComfyUI 调度…', progress: null }
        await deps.recordTaskHistoryStart({
          taskId: tid,
          mode: 'comfyui',
          prompt: promptSummary,
          requestAt: created.createdAt || Date.now(),
          providerId: prov.id,
          providerName: prov.name,
          model: wf.name,
        })
        if (state.data) {
          state.data.pendingTaskId = tid
          await saveSettings().catch(() => {})
        }
      }
      state.submitting = false
      notify()
      host.toast('已提交至 ComfyUI 执行')
      void deps.pollTasks()
    } catch (e: any) {
      await deps.recordTaskCreationFailure({
        id: `submit-failed-${Date.now()}-${Math.random().toString(16).slice(2)}`,
        prompt: promptSummary,
        mode: 'comfyui',
        requestAt: Date.now(),
        providerId: prov.id,
        providerName: prov.name,
        model: wf.name,
        failureReason: String(e?.message || e || '请求失败'),
      })
      state.submitting = false
      state.error = formatAiDrawError({
        hint: 'ComfyUI 提交失败',
        stage: '提交 ComfyUI 工作流',
        rawMessage: String(e?.message || e || '请求失败'),
      })
      notify()
    }
  }

  return {
    loadComfyWorkflows,
    setActiveComfyProviderId,
    addComfyProvider,
    duplicateComfyProvider,
    deleteComfyProvider,
    moveComfyProvider,
    saveComfyProvider,
    pingComfyProvider,
    syncComfyObjectInfo,
    importComfyWorkflow,
    setActiveComfyWorkflowId,
    renameComfyWorkflow,
    deleteComfyWorkflow,
    updateComfyParams,
    setComfyParamValue,
    resetComfyParamValues,
    setComfyPreserveSubfolder,
    pickComfyImageInput,
    setComfyImageInputFromRefLibrary,
    setComfyImageInputFromFile,
    clearComfyImageInput,
    generateComfy,
  }
}
