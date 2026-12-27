import type { AiDrawGateway } from '../gateway/types'
import type {
  AiDrawComfyProvider,
  AiDrawProvider,
  AiDrawSettings,
  PromptLibraryV1,
  RefLibraryIndexV1,
  UiMode,
} from '../core/schema'
import type { ComfyParamConfig, ComfyPingResult, ComfyWorkflowLibraryV1 } from '../core/comfyui'
import type { PickedImage } from '../core/imageCanvas'
import type { AiDrawGenerationDebugRecord } from '../shared/domain'
import type { AiDrawTaskHistoryItem } from '../core/taskHistory'

export const MAX_BATCH_COUNT = 20
export const MAX_REF_IMAGES = 8
export const MAX_REF_LIBRARY_IMPORT_COUNT = 12
export const REF_SHRINK_MAX_DIMENSION = 960
export const REF_SHRINK_IF_OVER_BYTES = 900 * 1024

export type AiDrawTaskItem = { id: string; status: string; prompt: string; at: number }
export type AiDrawImageHistoryItem = {
  savedPath: string
  // Full image data URL (shared by main output view and batch preview).
  dataUrl: string
  loading?: boolean
  error?: string
}

export type AiDrawEditState = {
  baseName: string
  baseDataUrl: string
  baseW: number
  baseH: number
  sel: { x: number; y: number; w: number; h: number } | null
}

export type AiDrawDebugRecord = AiDrawGenerationDebugRecord & { status?: string }

export type AiDrawControllerState = {
  loading: boolean
  submitting: boolean
  error: string
  prompt: string
  batchCount: string
  refImages: PickedImage[]
  refLibrary: {
    loading: boolean
    busy: boolean
    paths: string[]
    itemsByPath: Record<string, { dataUrl: string; loading: boolean; error: string }>
    indexLoading: boolean
    index: RefLibraryIndexV1 | null
  }
  data: AiDrawSettings | null
  outputDir: string
  savedPath: string
  imageDataUrl: string
  imageHistory: AiDrawImageHistoryItem[]
  imageHistoryIndex: number
  tasks: AiDrawTaskItem[]
  taskHistory: AiDrawTaskHistoryItem[]
  promptHistory: string[]
  promptHistoryIndex: number
  promptHistoryDraft: string
  promptLib: { loading: boolean; data: PromptLibraryV1 | null }
  uiMode: UiMode
  edit: AiDrawEditState
  lastDebugRecord: AiDrawDebugRecord | null
  comfy: {
    workflowsLoading: boolean
    workflows: ComfyWorkflowLibraryV1
    preserveSubfolder: boolean
    pingByProviderId: Record<string, { checking: boolean; result: ComfyPingResult | null; error: string }>
    objectInfoByProviderId: Record<string, { loading: boolean; data: Record<string, unknown>; totalNodeTypes: number; error: string }>
    uploadImagesByKey: Record<string, { name: string; dataUrl: string }>
    liveProgress: { taskId: string; message: string; progress: number | null } | null
  }
}

export type Listener = () => void
export type SortDropPosition = 'before' | 'after'
export type AiDrawImageImportTarget = 'reference' | 'editBase'
export type ImportableImage = {
  name?: string
  dataUrl?: string
  data_url?: string
  base64?: string
}

export type ControllerCoreContext = {
  gateway: AiDrawGateway
  state: AiDrawControllerState
  notify: () => void
  saveSettings: () => Promise<void>
  saveRefLibraryIndex: () => Promise<void>
  savePromptLibrary: () => Promise<void>
}

export type AiDrawController = {
  getState: () => AiDrawControllerState
  getRevision: () => number
  subscribe: (fn: Listener) => () => void
  init: () => Promise<void>
  dispose: () => void

  setPrompt: (text: string) => void
  setBatchCount: (text: string) => void
  switchPromptHistory: (direction: -1 | 1) => void

  setUiMode: (mode: UiMode) => Promise<void>

  pickRefImages: () => Promise<void>
  importImagesFromFiles: (files: File[], target: AiDrawImageImportTarget) => Promise<void>
  importClipboardImageAsEditBase: () => Promise<void>
  removeRefImage: (refId: string) => void
  clearRefImages: () => void
  refreshRefLibrary: () => Promise<void>
  ensureRefLibraryItemLoaded: (path: string) => void
  importRefLibraryFromPicker: (folderId?: string) => Promise<void>
  importRefLibraryImagesFromFiles: (files: File[], folderId?: string) => Promise<void>
  importClipboardImageToRefLibrary: (folderId?: string) => Promise<void>
  deleteRefLibraryItem: (path: string) => Promise<void>
  deleteRefLibraryItems: (paths: string[]) => Promise<void>
  addRefImageFromLibrary: (path: string) => Promise<void>
  loadRefLibraryIndex: () => Promise<void>
  setRefLibraryView: (view: { kind: 'all' | 'folder'; folderId?: string }) => Promise<void>
  addRefFolder: (name?: string, parentId?: string | null) => Promise<void>
  renameRefFolder: (folderId: string, name: string) => Promise<void>
  deleteRefFolder: (folderId: string) => Promise<void>
  moveRefFolder: (folderId: string, targetFolderId: string, position: SortDropPosition) => Promise<void>
  setRefItemFolderIds: (path: string, folderIds: string[]) => Promise<void>
  moveRefLibraryItemInFolder: (folderId: string, path: string, targetPath: string, position: SortDropPosition) => Promise<void>

  pickEditImage: () => Promise<void>
  clearEditImage: () => void
  setEditSelection: (sel: { x: number; y: number; w: number; h: number } | null) => void

  generate: () => Promise<void>
  cancelTask: (taskId: string) => Promise<void>
  cancelAllTasks: () => Promise<void>
  clearTaskHistory: () => Promise<void>

  refreshImageHistory: (preferPath?: string) => Promise<void>
  switchImageHistory: (direction: -1 | 1) => Promise<void>
  ensureImageHistoryItemLoaded: (savedPath: string) => void

  pickOutputDir: () => Promise<void>
  openOutputDir: () => Promise<void>
  exportOutputImages: (paths: string[]) => Promise<void>

  copyImage: () => Promise<void>
  saveImage: () => Promise<void>
  deleteCurrentOutputImage: () => Promise<void>
  deleteOutputImages: (paths: string[]) => Promise<void>

  setActiveProviderId: (providerId: string) => Promise<void>
  addProvider: () => Promise<void>
  duplicateProvider: (providerId: string, next?: Partial<AiDrawProvider> & { modelsText?: string }) => Promise<void>
  deleteProvider: (providerId: string) => Promise<void>
  moveProvider: (providerId: string, targetProviderId: string, position: SortDropPosition) => Promise<void>
  saveProvider: (providerId: string, next: Partial<AiDrawProvider> & { modelsText?: string }) => Promise<void>

  setActiveComfyProviderId: (providerId: string) => Promise<void>
  addComfyProvider: (preset?: Partial<AiDrawComfyProvider>) => Promise<void>
  duplicateComfyProvider: (providerId: string, next?: Partial<AiDrawComfyProvider>) => Promise<void>
  deleteComfyProvider: (providerId: string) => Promise<void>
  moveComfyProvider: (providerId: string, targetProviderId: string, position: SortDropPosition) => Promise<void>
  saveComfyProvider: (providerId: string, next: Partial<AiDrawComfyProvider>) => Promise<void>
  pingComfyProvider: (providerOverride?: AiDrawComfyProvider) => Promise<ComfyPingResult | null>
  syncComfyObjectInfo: (providerOverride?: AiDrawComfyProvider) => Promise<void>

  loadComfyWorkflows: () => Promise<void>
  importComfyWorkflow: (rawText: string, name?: string) => Promise<void>
  setActiveComfyWorkflowId: (workflowId: string) => Promise<void>
  renameComfyWorkflow: (workflowId: string, name: string) => Promise<void>
  deleteComfyWorkflow: (workflowId: string) => Promise<void>
  updateComfyParams: (workflowId: string, params: ComfyParamConfig[]) => Promise<void>
  setComfyParamValue: (key: string, value: unknown) => void
  resetComfyParamValues: () => Promise<void>
  setComfyPreserveSubfolder: (enabled: boolean) => void
  pickComfyImageInput: (key: string) => Promise<void>
  setComfyImageInputFromRefLibrary: (key: string, path: string) => Promise<void>
  setComfyImageInputFromFile: (key: string, file: File) => Promise<void>
  clearComfyImageInput: (key: string) => void
  generateComfy: () => Promise<void>

  loadPromptLibrary: () => Promise<void>
  setActivePromptFolderId: (folderId: string) => Promise<void>
  addPromptFolder: (name?: string) => Promise<void>
  renamePromptFolder: (folderId: string, name: string) => Promise<void>
  deletePromptFolder: (folderId: string) => Promise<void>
  movePromptFolder: (folderId: string, targetFolderId: string, position: SortDropPosition) => Promise<void>
  addPromptToActiveFolder: (text: string) => Promise<void>
  deletePrompt: (folderId: string, promptId: string) => Promise<void>
  movePrompt: (folderId: string, promptId: string, targetPromptId: string, position: SortDropPosition) => Promise<void>
  usePromptText: (text: string) => void

  saveDrawSettings: (patch: Partial<Pick<AiDrawSettings, 'autoSave' | 'shrinkRefImages' | 'debugMode' | 'promptHistoryLimit' | 'taskHistoryLimit' | 'requestTimeoutSec'>>) => Promise<void>
  clearPromptHistory: () => Promise<void>

  deletePromptHistoryItem: (text: string) => Promise<void>
  deletePromptHistoryItems: (texts: string[]) => Promise<void>
}
