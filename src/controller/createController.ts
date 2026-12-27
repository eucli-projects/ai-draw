import type { AiDrawGateway } from '../gateway/types'
import {
  UI_MODE_COMFYUI,
  UI_MODE_LOCAL_EDIT,
  UI_MODE_NORMAL,
  normalizePromptHistory,
  normalizePromptLibrary,
  normalizeRefLibraryIndex,
  normalizeSettings,
  normalizeUiMode,
} from '../core/schema'
import { defaultComfyWorkflowLibrary } from '../core/comfyui'
import { normalizeImageDataUrlOrBase64 } from '../core/images'
import type { AiDrawGenerationTask } from '../shared/domain'
import { normalizeTaskHistory } from '../core/taskHistory'
import { createComfyActions } from './comfyActions'
import { isTaskDone } from './controllerHelpers'
import type {
  AiDrawController,
  AiDrawControllerState,
  ControllerCoreContext,
  Listener,
} from './controllerTypes'
import { createGenerationActions } from './generationActions'
import { createPromptAndProviderActions } from './promptAndProviderActions'
import { createRefLibraryActions } from './refLibraryActions'

export type {
  AiDrawController,
  AiDrawControllerState,
  AiDrawDebugRecord,
  AiDrawEditState,
  AiDrawImageHistoryItem,
  AiDrawImageImportTarget,
  AiDrawTaskItem,
} from './controllerTypes'

const IMAGE_THUMB_MAX_CONCURRENT = 8

export function createAiDrawController(gateway: AiDrawGateway): AiDrawController {
  const {
    host,
    settingsStore,
    taskHistoryStore,
    promptLibraryStore,
    referenceLibraryIndexStore,
    outputImages,
    referenceImages,
    generation,
  } = gateway

  const listeners = new Set<Listener>()
  const imageLoadByPath = new Map<string, Promise<string>>()
  const imageThumbQueue: string[] = []
  const imageThumbQueued = new Set<string>()
  let imageThumbActive = 0
  let imageThumbDrainTimer: any = null
  let revision = 0
  let unsubscribeGeneration: (() => void) | null = null
  let unsubscribeStorage: (() => void) | null = null

  const state: AiDrawControllerState = {
    loading: true,
    submitting: false,
    error: '',
    prompt: '',
    batchCount: '1',
    refImages: [],
    refLibrary: { loading: false, busy: false, paths: [], itemsByPath: {}, indexLoading: false, index: null },
    data: null,
    outputDir: '',
    savedPath: '',
    imageDataUrl: '',
    imageHistory: [],
    imageHistoryIndex: -1,
    tasks: [],
    taskHistory: [],
    promptHistory: [],
    promptHistoryIndex: -1,
    promptHistoryDraft: '',
    promptLib: { loading: false, data: null },
    uiMode: UI_MODE_NORMAL,
    edit: { baseName: '', baseDataUrl: '', baseW: 0, baseH: 0, sel: null },
    lastDebugRecord: null,
    comfy: {
      workflowsLoading: false,
      workflows: defaultComfyWorkflowLibrary(),
      preserveSubfolder: true,
      pingByProviderId: {},
      objectInfoByProviderId: {},
      uploadImagesByKey: {},
      liveProgress: null,
    },
  }

  function notify() {
    revision++
    for (const fn of listeners) fn()
  }

  async function saveSettings() {
    if (!state.data) return
    await settingsStore.write(state.data)
  }

  async function saveRefLibraryIndex() {
    const d = state.refLibrary.index
    if (!d) return
    await referenceLibraryIndexStore.write(d).catch((e: any) => {
      host.toast(`参考图库收藏夹保存失败：${String(e?.message || e)}`)
    })
  }

  async function savePromptLibrary() {
    const d = state.promptLib.data
    if (!d) return
    await promptLibraryStore.write(d).catch(() => {})
  }

  const scheduleDrainImageThumbQueue = () => {
    if (imageThumbDrainTimer) return
    imageThumbDrainTimer = setTimeout(() => {
      imageThumbDrainTimer = null
      drainImageThumbQueue()
    }, 0)
  }

  const drainImageThumbQueue = () => {
    while (imageThumbActive < IMAGE_THUMB_MAX_CONCURRENT && imageThumbQueue.length) {
      const p = String(imageThumbQueue.pop() || '').trim()
      if (!p) continue
      imageThumbQueued.delete(p)

      const item = state.imageHistory.find((x) => String(x?.savedPath || '').trim() === p)
      if (!item || item.dataUrl || item.loading || imageLoadByPath.has(`thumb:${p}`)) continue

      item.loading = true
      item.error = ''
      notify()

      imageThumbActive++
      const job = outputImages.read(p)
        .then((x) => normalizeImageDataUrlOrBase64(x))
        .finally(() => {
          imageLoadByPath.delete(`thumb:${p}`)
          imageThumbActive = Math.max(0, imageThumbActive - 1)
          scheduleDrainImageThumbQueue()
        })

      imageLoadByPath.set(`thumb:${p}`, job)
      void job.then((u) => {
        const latest = state.imageHistory.find((x) => String(x?.savedPath || '').trim() === p)
        if (!latest) return
        if (!u || !u.startsWith('data:image/')) {
          latest.loading = false
          latest.error = '加载失败'
          notify()
          return
        }
        latest.dataUrl = u
        latest.loading = false
        latest.error = ''
        notify()
      }).catch(() => {
        const latest = state.imageHistory.find((x) => String(x?.savedPath || '').trim() === p)
        if (!latest) return
        latest.loading = false
        latest.error = '加载失败'
        notify()
      })
    }
  }

  function clearImageThumbQueue() {
    imageThumbQueue.length = 0
    imageThumbQueued.clear()
  }

  function enqueueImageThumb(savedPath: string) {
    const p = String(savedPath || '').trim()
    if (!p) return
    const item = state.imageHistory.find((x) => String(x?.savedPath || '').trim() === p)
    if (!item || item.dataUrl || item.loading || imageLoadByPath.has(`thumb:${p}`)) return
    if (imageThumbQueued.has(p)) return
    imageThumbQueued.add(p)
    imageThumbQueue.push(p)
    scheduleDrainImageThumbQueue()
  }

  const coreCtx: ControllerCoreContext = {
    gateway,
    state,
    notify,
    saveSettings,
    saveRefLibraryIndex,
    savePromptLibrary,
  }

  let addPromptHistoryRef: (text: string) => void = () => {}

  const refActions = createRefLibraryActions(coreCtx)
  const genActions = createGenerationActions(coreCtx, {
    addPromptHistory: (text) => addPromptHistoryRef(text),
    clearImageThumbQueue,
    enqueueImageThumb,
  })
  const promptProviderActions = createPromptAndProviderActions(coreCtx, {
    saveTaskHistory: genActions.saveTaskHistory,
  })
  addPromptHistoryRef = promptProviderActions.addPromptHistory

  const comfyActions = createComfyActions(coreCtx, {
    upsertTask: genActions.upsertTask,
    recordTaskHistoryStart: genActions.recordTaskHistoryStart,
    recordTaskCreationFailure: genActions.recordTaskCreationFailure,
    pollTasks: genActions.pollTasks,
  })

  async function generate() {
    const mode = normalizeUiMode(state.data?.uiMode)
    if (mode === UI_MODE_LOCAL_EDIT) {
      await genActions.generateLocalEdit()
      return
    }
    if (mode === UI_MODE_COMFYUI) {
      await comfyActions.generateComfy()
      return
    }
    await genActions.generateNormal()
  }

  async function syncExternalStorageChange(scope: string) {
    const target = String(scope || 'all').trim()
    if (target === 'settings' || target === 'all') {
      const saved = await settingsStore.read().catch(() => null)
      if (saved) {
        state.data = normalizeSettings(saved)
        state.promptHistory = normalizePromptHistory(state.data.promptHistory, state.data.promptHistoryLimit)
        notify()
      }
    }
    if (target === 'promptLibrary' || target === 'all') {
      const rawPrompt = await promptLibraryStore.read().catch(() => null)
      if (rawPrompt) {
        state.promptLib.data = normalizePromptLibrary(rawPrompt)
        notify()
      }
    }
    if (target === 'refLibrary' || target === 'all') {
      const [rawIdx, paths] = await Promise.all([
        referenceLibraryIndexStore.read().catch(() => null),
        referenceImages.list().catch(() => null),
      ])
      if (rawIdx) state.refLibrary.index = normalizeRefLibraryIndex(rawIdx)
      if (Array.isArray(paths)) state.refLibrary.paths = paths
      notify()
    }
    if (target === 'comfyWorkflows' || target === 'all') {
      await comfyActions.loadComfyWorkflows().catch(() => {})
    }
    if (target === 'outputImages' || target === 'all') {
      const dir = await outputImages.getOutputDir().catch(() => '')
      if (dir) state.outputDir = dir
      await genActions.refreshImageHistoryFromOutputDir().catch(() => {})
      notify()
    }
    if (target === 'taskHistory' || target === 'all') {
      const savedHistory = await taskHistoryStore.read().catch(() => null)
      if (Array.isArray(savedHistory)) {
        state.taskHistory = normalizeTaskHistory(savedHistory, state.data?.taskHistoryLimit)
        notify()
      }
    }
  }

  function dispose() {
    unsubscribeGeneration?.()
    unsubscribeGeneration = null
    unsubscribeStorage?.()
    unsubscribeStorage = null
  }

  async function init() {
    state.loading = true
    notify()

    const saved = await settingsStore.read().catch(() => null)
    state.data = normalizeSettings(saved)
    const taskHistorySaved = await taskHistoryStore.read().catch(() => null)
    state.taskHistory = normalizeTaskHistory(taskHistorySaved, state.data.taskHistoryLimit)
    state.uiMode = normalizeUiMode(state.data.uiMode)
    state.promptHistory = normalizePromptHistory(state.data.promptHistory, state.data.promptHistoryLimit)
    state.promptHistoryIndex = -1
    state.promptHistoryDraft = ''
    await saveSettings().catch(() => {})

    state.outputDir = await outputImages.getOutputDir().catch(() => '')

    state.tasks = []
    unsubscribeGeneration?.()
    unsubscribeGeneration = generation.subscribe((event) => {
      const task = (event as any)?.task as AiDrawGenerationTask | undefined
      if (!task?.id) return
      genActions.upsertTask({ id: task.id, status: task.status, prompt: task.prompt, at: task.createdAt })
      genActions.updateDebugRecordFromTask(task)
      if (event.type === 'progress' && task.mode === 'comfyui') {
        const msg = String(event.message || '').trim()
        const prog = typeof event.progress === 'number' && Number.isFinite(event.progress) ? event.progress : null
        if (msg || prog !== null) {
          state.comfy.liveProgress = {
            taskId: task.id,
            message: msg || state.comfy.liveProgress?.message || 'ComfyUI 执行中…',
            progress: prog ?? state.comfy.liveProgress?.progress ?? null,
          }
        }
      }
      if (isTaskDone(task.status)) {
        if (state.comfy.liveProgress?.taskId === task.id) {
          state.comfy.liveProgress = null
        }
        void genActions.applyTaskCompletion(task).finally(() => {
          genActions.removeTask(task.id)
          notify()
        })
      } else {
        notify()
      }
    })

    unsubscribeStorage?.()
    unsubscribeStorage = typeof gateway.onStorageChanged === 'function'
      ? gateway.onStorageChanged((event) => {
          void syncExternalStorageChange(event.scope)
        })
      : null

    const pending = await generation.list(50).catch(() => [])
    const running = Array.isArray(pending)
      ? pending.filter((t) => !isTaskDone(String((t as any)?.status || '')))
      : []
    for (const t of running) {
      const tid = String((t as any)?.id || '').trim()
      if (!tid) continue
      genActions.upsertTask({ id: tid, status: String((t as any).status || '') })
    }

    const savedPendingTaskId = String(state.data.pendingTaskId || '').trim()
    if (savedPendingTaskId && !running.some((t) => String((t as any)?.id || '').trim() === savedPendingTaskId)) {
      state.data.pendingTaskId = ''
      await saveSettings().catch(() => {})
    }

    state.loading = false
    notify()
    await genActions.refreshImageHistoryFromOutputDir()
    await promptProviderActions.loadPromptLibrary().catch(() => {})
    await refActions.loadRefLibraryIndex().catch(() => {})
    await comfyActions.loadComfyWorkflows().catch(() => {})
    if (genActions.getActiveTasks().length) void genActions.pollTasks()
  }

  return {
    getState: () => state,
    getRevision: () => revision,
    subscribe: (fn: Listener) => {
      listeners.add(fn)
      return () => listeners.delete(fn)
    },
    init,
    dispose,

    setPrompt: (text: string) => {
      state.prompt = String(text ?? '')
      notify()
    },
    setBatchCount: (text: string) => {
      state.batchCount = String(text ?? '')
      notify()
    },
    switchPromptHistory: promptProviderActions.switchPromptHistory,
    setUiMode: promptProviderActions.setUiMode,

    pickRefImages: refActions.pickRefImages,
    importImagesFromFiles: refActions.importImagesFromFiles,
    importClipboardImageAsEditBase: refActions.importClipboardImageAsEditBase,
    removeRefImage: (refId: string) => {
      const rid = String(refId || '').trim()
      if (!rid) return
      state.refImages = state.refImages.filter((x) => x && x.id !== rid)
      notify()
    },
    clearRefImages: () => {
      state.refImages = []
      notify()
    },
    refreshRefLibrary: refActions.refreshRefLibrary,
    ensureRefLibraryItemLoaded: refActions.ensureRefLibraryItemLoaded,
    importRefLibraryFromPicker: refActions.importRefLibraryFromPicker,
    importRefLibraryImagesFromFiles: refActions.importRefLibraryImagesFromFiles,
    importClipboardImageToRefLibrary: refActions.importClipboardImageToRefLibrary,
    deleteRefLibraryItem: refActions.deleteRefLibraryItem,
    deleteRefLibraryItems: refActions.deleteRefLibraryItems,
    addRefImageFromLibrary: refActions.addRefImageFromLibrary,
    loadRefLibraryIndex: refActions.loadRefLibraryIndex,
    setRefLibraryView: refActions.setRefLibraryView,
    addRefFolder: refActions.addRefFolder,
    renameRefFolder: refActions.renameRefFolder,
    deleteRefFolder: refActions.deleteRefFolder,
    moveRefFolder: refActions.moveRefFolder,
    setRefItemFolderIds: refActions.setRefItemFolderIds,
    moveRefLibraryItemInFolder: refActions.moveRefLibraryItemInFolder,

    pickEditImage: refActions.pickEditImage,
    clearEditImage: refActions.clearEditImage,
    setEditSelection: refActions.setEditSelection,

    generate,
    cancelTask: genActions.cancelTask,
    cancelAllTasks: genActions.cancelAllTasks,
    clearTaskHistory: genActions.clearTaskHistory,

    refreshImageHistory: genActions.refreshImageHistoryFromOutputDir,
    switchImageHistory: genActions.switchImageHistory,
    ensureImageHistoryItemLoaded: genActions.ensureImageHistoryItemLoaded,

    pickOutputDir: genActions.pickOutputDir,
    openOutputDir: genActions.openOutputDir,
    exportOutputImages: genActions.exportOutputImages,

    copyImage: genActions.copyImage,
    saveImage: genActions.saveImage,
    deleteCurrentOutputImage: genActions.deleteCurrentOutputImage,
    deleteOutputImages: genActions.deleteOutputImages,

    setActiveProviderId: promptProviderActions.setActiveProviderId,
    addProvider: promptProviderActions.addProvider,
    duplicateProvider: promptProviderActions.duplicateProvider,
    deleteProvider: promptProviderActions.deleteProvider,
    moveProvider: promptProviderActions.moveProvider,
    saveProvider: promptProviderActions.saveProvider,

    setActiveComfyProviderId: comfyActions.setActiveComfyProviderId,
    addComfyProvider: comfyActions.addComfyProvider,
    duplicateComfyProvider: comfyActions.duplicateComfyProvider,
    deleteComfyProvider: comfyActions.deleteComfyProvider,
    moveComfyProvider: comfyActions.moveComfyProvider,
    saveComfyProvider: comfyActions.saveComfyProvider,
    pingComfyProvider: comfyActions.pingComfyProvider,
    syncComfyObjectInfo: comfyActions.syncComfyObjectInfo,

    loadComfyWorkflows: comfyActions.loadComfyWorkflows,
    importComfyWorkflow: comfyActions.importComfyWorkflow,
    setActiveComfyWorkflowId: comfyActions.setActiveComfyWorkflowId,
    renameComfyWorkflow: comfyActions.renameComfyWorkflow,
    deleteComfyWorkflow: comfyActions.deleteComfyWorkflow,
    updateComfyParams: comfyActions.updateComfyParams,
    setComfyParamValue: comfyActions.setComfyParamValue,
    resetComfyParamValues: comfyActions.resetComfyParamValues,
    setComfyPreserveSubfolder: comfyActions.setComfyPreserveSubfolder,
    pickComfyImageInput: comfyActions.pickComfyImageInput,
    setComfyImageInputFromRefLibrary: comfyActions.setComfyImageInputFromRefLibrary,
    setComfyImageInputFromFile: comfyActions.setComfyImageInputFromFile,
    clearComfyImageInput: comfyActions.clearComfyImageInput,
    generateComfy: comfyActions.generateComfy,

    loadPromptLibrary: promptProviderActions.loadPromptLibrary,
    setActivePromptFolderId: promptProviderActions.setActivePromptFolderId,
    addPromptFolder: promptProviderActions.addPromptFolder,
    renamePromptFolder: promptProviderActions.renamePromptFolder,
    deletePromptFolder: promptProviderActions.deletePromptFolder,
    movePromptFolder: promptProviderActions.movePromptFolder,
    addPromptToActiveFolder: promptProviderActions.addPromptToActiveFolder,
    deletePrompt: promptProviderActions.deletePrompt,
    movePrompt: promptProviderActions.movePrompt,
    usePromptText: promptProviderActions.usePromptText,

    saveDrawSettings: promptProviderActions.saveDrawSettings,
    clearPromptHistory: promptProviderActions.clearPromptHistory,

    deletePromptHistoryItem: promptProviderActions.deletePromptHistoryItem,
    deletePromptHistoryItems: promptProviderActions.deletePromptHistoryItems,
  }
}
