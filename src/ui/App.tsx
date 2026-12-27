import * as React from 'react'
import { CssBaseline, ThemeProvider } from '@mui/material'
import type { AiDrawGateway } from '../gateway/types'
import { createAiDrawController } from '../controller/createController'
import { UI_MODE_COMFYUI, UI_MODE_LOCAL_EDIT, UI_MODE_NORMAL, type UiMode } from '../core/schema'
import { createClaudeTheme } from './theme'
import { useLazyListLimit } from './hooks/useLazyListLimit'
import { ImageLightboxDialog } from './components/ImageLightboxDialog'
import { createProviderDraft, type ProviderDraft } from './components/ProviderSettingsPanel'
import { createComfyProviderDraft, type ComfyProviderDraft } from './components/ComfyProviderSettingsPanel'
import { resolveSortMovePosition } from './components/SortableDnd'
import {
  activeComfyProviderFromState,
  activeProviderFromState,
  clipboardDataMayContainImage,
  getClipboardImageFiles,
  isEditablePasteTarget,
  resolveLightboxView,
  type AiDrawRuntimeCommand,
  type LightboxState,
  type SettingsTab,
} from './sections/AppHelpers'
import { WorkspacePanels } from './sections/WorkspacePanels'
import { SettingsModal } from './sections/SettingsModal'
import { PromptDialogs } from './sections/PromptDialogs'
import { OutputGalleryDialog } from './sections/OutputGalleryDialog'
import { RefLibraryDialog } from './sections/RefLibraryDialog'
import { TaskAndDebugDialogs } from './sections/TaskAndDebugDialogs'

export type { AiDrawRuntimeCommand } from './sections/AppHelpers'

function useAiDrawController(gateway: AiDrawGateway) {
  const controller = React.useMemo(() => createAiDrawController(gateway), [gateway])
  React.useEffect(() => {
    void controller.init()
    return () => {}
  }, [controller])

  // 注意：controller 内部是“原地修改 state 对象”，所以 getSnapshot 不能直接返回同一个引用。
  // 用 revision 作为快照触发重渲染，然后在 render 时读取最新 state。
  React.useSyncExternalStore(controller.subscribe, controller.getRevision, controller.getRevision)
  const revision = controller.getRevision()
  const state = controller.getState()
  return { controller, state, revision }
}

export function AiDrawApp(props: { gateway: AiDrawGateway; command?: AiDrawRuntimeCommand | null; onCommandHandled?: (seq: number) => void }) {
  const { gateway, command, onCommandHandled } = props
  const { host } = gateway
  const theme = React.useMemo(() => createClaudeTheme(), [])
  const { controller, state, revision } = useAiDrawController(gateway)

  const data = state.data
  const provider = activeProviderFromState(data)
  const providers = Array.isArray(data?.providers) ? data!.providers : []
  const comfyProvider = activeComfyProviderFromState(data)
  const comfyProviders = Array.isArray(data?.comfyProviders) ? data!.comfyProviders : []

  const [settingsOpen, setSettingsOpen] = React.useState(false)
  const [promptLibOpen, setPromptLibOpen] = React.useState(false)
  const [promptHistoryOpen, setPromptHistoryOpen] = React.useState(false)
  const [promptHistoryMultiMode, setPromptHistoryMultiMode] = React.useState(false)
  const [promptHistorySelectedTexts, setPromptHistorySelectedTexts] = React.useState<string[]>([])
  const [promptHistoryDeleteConfirm, setPromptHistoryDeleteConfirm] = React.useState<{ open: boolean; texts: string[] }>({ open: false, texts: [] })
  const [promptHistoryItemMenu, setPromptHistoryItemMenu] = React.useState<{ open: boolean; x: number; y: number; text: string }>(
    { open: false, x: 0, y: 0, text: '' },
  )
  const [refLibraryOpen, setRefLibraryOpen] = React.useState(false)
  const [imageGalleryOpen, setImageGalleryOpen] = React.useState(false)
  const [imageGalleryMultiMode, setImageGalleryMultiMode] = React.useState(false)
  const [imageGallerySelectedPaths, setImageGallerySelectedPaths] = React.useState<string[]>([])
  const [imageGalleryExporting, setImageGalleryExporting] = React.useState(false)
  const [imageGalleryDeleteConfirm, setImageGalleryDeleteConfirm] = React.useState<{ open: boolean; paths: string[] }>({ open: false, paths: [] })
  const [imageGalleryLimit, setImageGalleryLimit] = React.useState(36)
  const imageGalleryScrollRef = React.useRef<HTMLDivElement | null>(null)
  const imageGallerySentinelRef = React.useRef<HTMLDivElement | null>(null)
  const [settingsTab, setSettingsTab] = React.useState<SettingsTab>('provider')
  const [refLibraryLimit, setRefLibraryLimit] = React.useState(36)
  const refLibraryScrollRef = React.useRef<HTMLDivElement | null>(null)
  const refLibrarySentinelRef = React.useRef<HTMLDivElement | null>(null)
  const [taskAnchorEl, setTaskAnchorEl] = React.useState<HTMLElement | null>(null)
  const [taskHistoryOpen, setTaskHistoryOpen] = React.useState(false)
  const [taskHistoryMenuAnchorEl, setTaskHistoryMenuAnchorEl] = React.useState<HTMLElement | null>(null)
  const [taskHistoryClearConfirmOpen, setTaskHistoryClearConfirmOpen] = React.useState(false)
  const [imageDetailAnchorEl, setImageDetailAnchorEl] = React.useState<HTMLElement | null>(null)
  const [normalMoreAnchorEl, setNormalMoreAnchorEl] = React.useState<HTMLElement | null>(null)
  const [deleteConfirmOpen, setDeleteConfirmOpen] = React.useState(false)
  const [providerSortMode, setProviderSortMode] = React.useState(false)
  const [comfyProviderSortMode, setComfyProviderSortMode] = React.useState(false)
  const [promptFolderSortMode, setPromptFolderSortMode] = React.useState(false)
  const [promptItemSortMode, setPromptItemSortMode] = React.useState(false)
  const [refFolderSortMode, setRefFolderSortMode] = React.useState(false)
  const [refItemSortMode, setRefItemSortMode] = React.useState(false)
  const [refLibraryItemMenu, setRefLibraryItemMenu] = React.useState<{ el: HTMLElement | null; path: string }>({ el: null, path: '' })
  const [refFolderExpanded, setRefFolderExpanded] = React.useState<Record<string, boolean>>({})
  const [refFolderMenu, setRefFolderMenu] = React.useState<{ folderId: string; x: number; y: number; name: string }>(
    { folderId: '', x: 0, y: 0, name: '' },
  )
  const [addRefFolderDialog, setAddRefFolderDialog] = React.useState<{ open: boolean; parentId: string | null; name: string }>(
    { open: false, parentId: null, name: '' },
  )
  const [renameRefFolderDialog, setRenameRefFolderDialog] = React.useState<{ open: boolean; folderId: string; name: string }>(
    { open: false, folderId: '', name: '' },
  )
  const [deleteRefFolderConfirm, setDeleteRefFolderConfirm] = React.useState<{ open: boolean; folderId: string; name: string }>(
    { open: false, folderId: '', name: '' },
  )
  const [assignRefFolderDialog, setAssignRefFolderDialog] = React.useState<{
    open: boolean
    mode: 'set' | 'add'
    paths: string[]
    folderIds: string[]
  }>({ open: false, mode: 'set', paths: [], folderIds: [] })
  const [refMultiMode, setRefMultiMode] = React.useState(false)
  const [refSelectedPaths, setRefSelectedPaths] = React.useState<string[]>([])
  const [refMultiBusy, setRefMultiBusy] = React.useState(false)
  const [refMultiDeleteConfirm, setRefMultiDeleteConfirm] = React.useState<{ open: boolean; paths: string[] }>({ open: false, paths: [] })

  const [providerDeleteConfirm, setProviderDeleteConfirm] = React.useState<{ open: boolean; providerId: string; name: string }>({
    open: false,
    providerId: '',
    name: '',
  })
  const [comfyProviderDeleteConfirm, setComfyProviderDeleteConfirm] = React.useState<{ open: boolean; providerId: string; name: string }>({
    open: false,
    providerId: '',
    name: '',
  })

  const [promptFolderMenu, setPromptFolderMenu] = React.useState<{ folderId: string; x: number; y: number; name: string }>(
    { folderId: '', x: 0, y: 0, name: '' },
  )
  const [renamePromptFolderDialog, setRenamePromptFolderDialog] = React.useState<{ open: boolean; folderId: string; name: string }>(
    { open: false, folderId: '', name: '' },
  )
  const [deletePromptFolderConfirm, setDeletePromptFolderConfirm] = React.useState<{ open: boolean; folderId: string; name: string }>(
    { open: false, folderId: '', name: '' },
  )

  const [promptItemMenu, setPromptItemMenu] = React.useState<{ el: HTMLElement | null; folderId: string; promptId: string }>({
    el: null,
    folderId: '',
    promptId: '',
  })
  const [deletePromptConfirm, setDeletePromptConfirm] = React.useState<{ open: boolean; folderId: string; promptId: string }>({
    open: false,
    folderId: '',
    promptId: '',
  })

  const [addPromptItemDialog, setAddPromptItemDialog] = React.useState<{ open: boolean; text: string }>({ open: false, text: '' })

  const [promptHistoryQuery, setPromptHistoryQuery] = React.useState('')
  const [imageGalleryQuery, setImageGalleryQuery] = React.useState('')

  const [providerDraft, setProviderDraft] = React.useState<ProviderDraft | null>(null)
  const [comfyDraftOverride, setComfyDraftOverride] = React.useState<{ id: string; draft: ComfyProviderDraft } | null>(null)
  const comfyProviderDraft: ComfyProviderDraft | null = comfyProvider
    ? comfyDraftOverride?.id === comfyProvider.id
      ? comfyDraftOverride.draft
      : createComfyProviderDraft(comfyProvider)
    : null
  const [drawSettingsDraft, setDrawSettingsDraft] = React.useState<any>(null)
  const [debugDialogOpen, setDebugDialogOpen] = React.useState(false)
  const promptInputRef = React.useRef<HTMLTextAreaElement | null>(null)

  const [lightbox, setLightbox] = React.useState<LightboxState>({ open: false })

  const closeTransientPanels = React.useCallback(() => {
    setPromptLibOpen(false)
    setPromptHistoryOpen(false)
    setPromptHistoryMultiMode(false)
    setPromptHistorySelectedTexts([])
    setPromptHistoryDeleteConfirm({ open: false, texts: [] })
    setPromptHistoryItemMenu({ open: false, x: 0, y: 0, text: '' })
    setRefLibraryOpen(false)
    setImageGalleryOpen(false)
    setImageGalleryMultiMode(false)
    setImageGallerySelectedPaths([])
    setImageGalleryExporting(false)
    setImageGalleryDeleteConfirm({ open: false, paths: [] })
    setImageDetailAnchorEl(null)
    setNormalMoreAnchorEl(null)
    setDeleteConfirmOpen(false)
    setTaskAnchorEl(null)
    setTaskHistoryOpen(false)
    setTaskHistoryMenuAnchorEl(null)
    setTaskHistoryClearConfirmOpen(false)
    setProviderDeleteConfirm({ open: false, providerId: '', name: '' })
    setComfyProviderDeleteConfirm({ open: false, providerId: '', name: '' })
    setRefLibraryItemMenu({ el: null, path: '' })
    setRefFolderMenu({ folderId: '', x: 0, y: 0, name: '' })
    setAddRefFolderDialog({ open: false, parentId: null, name: '' })
    setRenameRefFolderDialog({ open: false, folderId: '', name: '' })
    setDeleteRefFolderConfirm({ open: false, folderId: '', name: '' })
    setAssignRefFolderDialog({ open: false, mode: 'set', paths: [], folderIds: [] })
    setRefMultiMode(false)
    setRefSelectedPaths([])
    setRefMultiDeleteConfirm({ open: false, paths: [] })
    setPromptFolderMenu({ folderId: '', x: 0, y: 0, name: '' })
    setRenamePromptFolderDialog({ open: false, folderId: '', name: '' })
    setDeletePromptFolderConfirm({ open: false, folderId: '', name: '' })
    setPromptItemMenu({ el: null, folderId: '', promptId: '' })
    setDeletePromptConfirm({ open: false, folderId: '', promptId: '' })
    setAddPromptItemDialog({ open: false, text: '' })
    setDebugDialogOpen(false)
    setLightbox({ open: false })
  }, [])

  const openProviderSettings = React.useCallback(() => {
    closeTransientPanels()
    setComfyDraftOverride(null)
    setSettingsTab('provider')
    setSettingsOpen(true)
  }, [closeTransientPanels])

  const openComfyProviderSettings = React.useCallback(() => {
    closeTransientPanels()
    setComfyDraftOverride(null)
    setSettingsTab('comfyui')
    setSettingsOpen(true)
  }, [closeTransientPanels])

  React.useEffect(() => {
    const commandId = String(command?.id || '').trim()
    if (!commandId) return
    if (state.loading) return

    if (commandId === 'open-settings' || commandId === 'provider-settings') {
      openProviderSettings()
      onCommandHandled?.(command!.seq)
      return
    }

    host.toast(`未知命令：${commandId}`)
    onCommandHandled?.(command!.seq)
  }, [command, state.loading, host, onCommandHandled, openProviderSettings])

  React.useEffect(() => {
    if (!settingsOpen) return
    setProviderDraft(createProviderDraft(provider))
  }, [settingsOpen, provider?.id])

  React.useEffect(() => {
    if (!settingsOpen) return
    if (data) {
      setDrawSettingsDraft({
        autoSave: !!data.autoSave,
        shrinkRefImages: data.shrinkRefImages !== false,
        debugMode: !!data.debugMode,
        promptHistoryLimit: String(data.promptHistoryLimit ?? ''),
        taskHistoryLimit: String(data.taskHistoryLimit ?? ''),
        requestTimeoutSec: String(data.requestTimeoutSec ?? ''),
      })
    }
  }, [settingsOpen, data?.autoSave, data?.shrinkRefImages, data?.debugMode, data?.promptHistoryLimit, data?.taskHistoryLimit, data?.requestTimeoutSec])

  React.useEffect(() => {
    if (!refLibraryOpen) return
    setRefLibraryLimit(36)
    setRefMultiMode(false)
    setRefSelectedPaths([])
    const root = refLibraryScrollRef.current
    if (root) root.scrollTop = 0
    void controller.loadRefLibraryIndex()
    void controller.refreshRefLibrary()
  }, [refLibraryOpen, controller])

  React.useEffect(() => {
    if (!imageGalleryOpen) return
    setImageGalleryLimit(36)
    setImageGalleryMultiMode(false)
    setImageGallerySelectedPaths([])
    const root = imageGalleryScrollRef.current
    if (root) root.scrollTop = 0
  }, [imageGalleryOpen])

  const refIndex = state.refLibrary.index
  const refFolders = Array.isArray(refIndex?.folders) ? refIndex!.folders : []
  const refFolderIdsByPath = refIndex && typeof (refIndex as any).folderIdsByPath === 'object' ? (refIndex as any).folderIdsByPath : {}
  const refFolderItemOrderByFolderId =
    refIndex && typeof (refIndex as any).folderItemOrderByFolderId === 'object' ? (refIndex as any).folderItemOrderByFolderId : {}
  const refActiveView = refIndex?.activeView || { kind: 'all' as const, folderId: refFolders[0]?.id || '' }

  const refFolderById = React.useMemo(() => {
    const m = new Map<string, any>()
    for (const f of refFolders) m.set(String((f as any)?.id || ''), f)
    return m
  }, [revision])

  const refChildrenByParent = React.useMemo(() => {
    const map = new Map<string, string[]>()
    for (const f of refFolders) {
      const pid = String((f as any)?.parentId || '')
      const arr = map.get(pid) || []
      arr.push(String((f as any)?.id || ''))
      map.set(pid, arr)
    }
    return map
  }, [revision])

  const getRefItemFolderIds = React.useCallback((p: string) => {
    const raw = (refFolderIdsByPath as any)?.[p]
    return Array.isArray(raw) ? raw.map((x: any) => String(x || '').trim()).filter(Boolean) : []
  }, [revision])

  const refVisiblePathsAll = React.useMemo(() => {
    const paths = Array.isArray(state.refLibrary.paths) ? state.refLibrary.paths : []
    if (refActiveView.kind === 'all') return paths
    const fid = String(refActiveView.folderId || '').trim()
    if (!fid) return paths
    const members = paths.filter((p) => getRefItemFolderIds(p).includes(fid))
    const memberSet = new Set(members)
    const rawOrder = Array.isArray((refFolderItemOrderByFolderId as any)?.[fid]) ? (refFolderItemOrderByFolderId as any)[fid] : []
    const ordered: string[] = []
    for (const item of rawOrder) {
      const path = String(item || '').trim()
      if (!path || !memberSet.has(path) || ordered.includes(path)) continue
      ordered.push(path)
    }
    for (const path of members) {
      if (!ordered.includes(path)) ordered.push(path)
    }
    return ordered
  }, [revision])

  const promptFolders = Array.isArray(state.promptLib.data?.folders) ? state.promptLib.data!.folders : []
  const activePromptFolderId = String(state.promptLib.data?.activeFolderId || '')
  const activePromptFolder = promptFolders.find((x) => x.id === activePromptFolderId) || promptFolders[0] || null
  const activePrompts = activePromptFolder?.prompts || []
  const promptFolderIds = React.useMemo(() => promptFolders.map((f) => f.id), [promptFolders])
  const activePromptIds = React.useMemo(() => activePrompts.map((p) => p.id), [activePrompts])
  const refRootFolderIds = React.useMemo(() => refChildrenByParent.get('') || [], [refChildrenByParent])

  const refActiveViewKey = refActiveView.kind === 'all' ? 'all' : `folder:${String(refActiveView.folderId || '').trim()}`
  const refSelectedSet = React.useMemo(() => new Set(refSelectedPaths), [refSelectedPaths])
  const refSelectedCount = refSelectedSet.size
  const refLibrarySelectedPathSet = React.useMemo(
    () =>
      new Set(
        (Array.isArray(state.refImages) ? state.refImages : [])
          .map((img) => String((img as any)?.sourcePath || '').trim())
          .filter(Boolean),
      ),
    [revision],
  )

  React.useEffect(() => {
    if (!refLibraryOpen) return
    setRefSelectedPaths([])
  }, [refLibraryOpen, refActiveViewKey])

  React.useEffect(() => {
    if (promptLibOpen) return
    setPromptFolderSortMode(false)
    setPromptItemSortMode(false)
  }, [promptLibOpen])

  React.useEffect(() => {
    if (refLibraryOpen) return
    setRefFolderSortMode(false)
    setRefItemSortMode(false)
  }, [refLibraryOpen])

  React.useEffect(() => {
    if (settingsOpen && settingsTab === 'provider') return
    setProviderSortMode(false)
  }, [settingsOpen, settingsTab])

  React.useEffect(() => {
    setPromptItemSortMode(false)
  }, [activePromptFolder?.id])

  React.useEffect(() => {
    setRefItemSortMode(false)
  }, [refActiveViewKey])

  const refFolderImageCountById = React.useMemo(() => {
    const out: Record<string, number> = {}
    for (const p of Array.isArray(state.refLibrary.paths) ? state.refLibrary.paths : []) {
      for (const fid of getRefItemFolderIds(p)) out[fid] = (out[fid] || 0) + 1
    }
    return out
  }, [revision])

  React.useEffect(() => {
    if (!refLibraryOpen) return
    const slice = refVisiblePathsAll.slice(0, Math.max(0, refLibraryLimit))
    for (const p of slice) controller.ensureRefLibraryItemLoaded(p)
  }, [refLibraryOpen, refLibraryLimit, refVisiblePathsAll, controller])

  useLazyListLimit({
    enabled: refLibraryOpen,
    total: refVisiblePathsAll.length,
    limit: refLibraryLimit,
    setLimit: setRefLibraryLimit,
    rootRef: refLibraryScrollRef,
    sentinelRef: refLibrarySentinelRef,
  })

  const toggleRefSelected = React.useCallback((path: string) => {
    const p = String(path || '').trim()
    if (!p) return
    setRefSelectedPaths((prev) => {
      const set = new Set(prev)
      if (set.has(p)) set.delete(p)
      else set.add(p)
      return Array.from(set)
    })
  }, [])

  const clearRefSelection = React.useCallback(() => {
    setRefSelectedPaths([])
  }, [])

  const handlePromptFolderMove = React.useCallback(
    (activeId: string, overId: string) => {
      const position = resolveSortMovePosition(promptFolderIds, activeId, overId)
      if (!position) return
      void controller.movePromptFolder(activeId, overId, position)
    },
    [controller, promptFolderIds],
  )

  const handlePromptItemMove = React.useCallback(
    (activeId: string, overId: string) => {
      const folderId = String(activePromptFolder?.id || '')
      if (!folderId) return
      const position = resolveSortMovePosition(activePromptIds, activeId, overId)
      if (!position) return
      void controller.movePrompt(folderId, activeId, overId, position)
    },
    [activePromptFolder?.id, activePromptIds, controller],
  )

  const handleRefFolderMove = React.useCallback(
    (activeId: string, overId: string) => {
      const active = refFolderById.get(activeId)
      const over = refFolderById.get(overId)
      if (!active || !over) return
      if (String(active.parentId || '') !== String(over.parentId || '')) return
      const siblings = refChildrenByParent.get(String(active.parentId || '')) || []
      const position = resolveSortMovePosition(siblings, activeId, overId)
      if (!position) return
      void controller.moveRefFolder(activeId, overId, position)
    },
    [controller, refChildrenByParent, refFolderById],
  )

  const handleRefItemMove = React.useCallback(
    (activeId: string, overId: string) => {
      if (refActiveView.kind !== 'folder') return
      const folderId = String(refActiveView.folderId || '')
      if (!folderId) return
      const position = resolveSortMovePosition(refVisiblePathsAll, activeId, overId)
      if (!position) return
      void controller.moveRefLibraryItemInFolder(folderId, activeId, overId, position)
    },
    [controller, refActiveView, refVisiblePathsAll],
  )

  const handleProviderMove = React.useCallback(
    (activeId: string, overId: string, position: 'before' | 'after') => {
      void controller.moveProvider(activeId, overId, position)
    },
    [controller],
  )

  const handleComfyProviderMove = React.useCallback(
    (activeId: string, overId: string, position: 'before' | 'after') => {
      void controller.moveComfyProvider(activeId, overId, position)
    },
    [controller],
  )

  const rawUiMode = String(state.uiMode || UI_MODE_NORMAL)
  const uiMode: UiMode =
    rawUiMode === UI_MODE_LOCAL_EDIT ? UI_MODE_LOCAL_EDIT : rawUiMode === UI_MODE_COMFYUI ? UI_MODE_COMFYUI : UI_MODE_NORMAL
  const autoSave = !!data?.autoSave

  const imageIndexText =
    state.imageHistory.length && state.imageHistoryIndex >= 0
      ? `${state.imageHistoryIndex + 1}/${state.imageHistory.length}`
      : `0/${state.imageHistory.length}`

  const canImagePrev = state.imageHistory.length > 0 && (state.imageHistoryIndex === -1 || state.imageHistoryIndex > 0)
  const canImageNext = state.imageHistory.length > 0 && state.imageHistoryIndex >= 0 && state.imageHistoryIndex < state.imageHistory.length - 1

  const promptHistoryListNewestFirst = React.useMemo(() => {
    const list = Array.isArray(state.promptHistory) ? state.promptHistory : []
    return list.slice().reverse()
  }, [revision])

  const promptHistoryFiltered = React.useMemo(() => {
    const q = String(promptHistoryQuery || '').trim().toLowerCase()
    const list = promptHistoryListNewestFirst
    if (!q) return list
    return list.filter((x) => String(x || '').toLowerCase().includes(q))
  }, [promptHistoryListNewestFirst, promptHistoryQuery])

  const togglePromptHistorySelected = React.useCallback((text: string) => {
    const t = String(text || '').trim()
    if (!t) return
    setPromptHistorySelectedTexts((prev) => {
      const set = new Set(prev.map((x) => String(x || '').trim()).filter(Boolean))
      if (set.has(t)) set.delete(t)
      else set.add(t)
      return Array.from(set)
    })
  }, [])

  const clearPromptHistorySelection = React.useCallback(() => {
    setPromptHistorySelectedTexts([])
  }, [])

  const promptHistorySelectedSet = React.useMemo(
    () => new Set(promptHistorySelectedTexts.map((x) => String(x || '').trim()).filter(Boolean)),
    [promptHistorySelectedTexts],
  )
  const promptHistorySelectedCount = promptHistorySelectedSet.size

  React.useEffect(() => {
    if (!promptHistoryOpen) return
    clearPromptHistorySelection()
    setPromptHistoryItemMenu({ open: false, x: 0, y: 0, text: '' })
  }, [promptHistoryOpen, clearPromptHistorySelection])

  const imageHistoryListNewestFirst = React.useMemo(() => {
    const list = Array.isArray(state.imageHistory) ? state.imageHistory : []
    return list.slice().reverse()
  }, [revision])

  const imageHistoryFiltered = React.useMemo(() => {
    const q = String(imageGalleryQuery || '').trim().toLowerCase()
    const list = imageHistoryListNewestFirst
    if (!q) return list
    return list.filter((it) => String(it?.savedPath || '').toLowerCase().includes(q))
  }, [imageHistoryListNewestFirst, imageGalleryQuery])

  const imageGallerySelectedSet = React.useMemo(
    () => new Set(imageGallerySelectedPaths.map((x) => String(x || '').trim()).filter(Boolean)),
    [imageGallerySelectedPaths],
  )
  const imageGallerySelectedCount = imageGallerySelectedSet.size
  const imageGalleryShownCount = Math.min(Math.max(0, imageGalleryLimit), imageHistoryFiltered.length)

  const toggleImageGallerySelected = React.useCallback((savedPath: string) => {
    const p = String(savedPath || '').trim()
    if (!p) return
    setImageGallerySelectedPaths((prev) => {
      const set = new Set(prev.map((x) => String(x || '').trim()).filter(Boolean))
      if (set.has(p)) set.delete(p)
      else set.add(p)
      return Array.from(set)
    })
  }, [])

  const clearImageGallerySelection = React.useCallback(() => {
    setImageGallerySelectedPaths([])
  }, [])

  React.useEffect(() => {
    if (!imageGalleryOpen) return
    clearImageGallerySelection()
  }, [imageGalleryOpen, imageGalleryQuery, clearImageGallerySelection])

  const openRefImagesLightbox = React.useCallback(
    (refId: string) => {
      const id0 = String(refId || '').trim()
      if (!id0) return
      const ids = (Array.isArray(state.refImages) ? state.refImages : []).map((x) => String((x as any)?.id || '').trim()).filter(Boolean)
      const index = ids.indexOf(id0)
      if (index < 0) return
      setLightbox({ open: true, kind: 'refImages', ids, index })
    },
    [revision],
  )

  const openRefLibraryLightbox = React.useCallback(
    (path: string) => {
      const p = String(path || '').trim()
      if (!p) return
      const paths = refVisiblePathsAll.slice()
      const index = paths.indexOf(p)
      if (index < 0) return
      controller.ensureRefLibraryItemLoaded(p)
      setLightbox({ open: true, kind: 'refLibrary', paths, index })
    },
    [controller, refVisiblePathsAll],
  )

  const openOutputGalleryLightbox = React.useCallback(
    (savedPath: string) => {
      const p = String(savedPath || '').trim()
      if (!p) return
      const paths = imageHistoryFiltered.map((it) => String(it?.savedPath || '').trim()).filter(Boolean)
      const index = paths.indexOf(p)
      if (index < 0) return
      controller.ensureImageHistoryItemLoaded(p)
      setLightbox({ open: true, kind: 'outputGallery', paths, index })
    },
    [controller, imageHistoryFiltered],
  )

  React.useEffect(() => {
    if (!lightbox.open) return
    if (lightbox.kind === 'refLibrary') {
      const p = String(lightbox.paths[lightbox.index] || '').trim()
      if (p) controller.ensureRefLibraryItemLoaded(p)
      return
    }
    if (lightbox.kind === 'outputGallery') {
      const p = String(lightbox.paths[lightbox.index] || '').trim()
      if (p) controller.ensureImageHistoryItemLoaded(p)
    }
  }, [lightbox, controller])

  const lightboxClose = React.useCallback(() => setLightbox({ open: false }), [])
  const lightboxPrev = React.useCallback(() => {
    setLightbox((s) => {
      if (!s.open) return s
      const next = Math.max(0, Math.floor(Number((s as any).index) || 0) - 1)
      return (s as any).index === next ? s : ({ ...(s as any), index: next } as any)
    })
  }, [])
  const lightboxNext = React.useCallback(() => {
    setLightbox((s) => {
      if (!s.open) return s
      const list = (s as any).ids || (s as any).paths || []
      const max = Math.max(0, (Array.isArray(list) ? list.length : 0) - 1)
      const next = Math.min(max, Math.floor(Number((s as any).index) || 0) + 1)
      return (s as any).index === next ? s : ({ ...(s as any), index: next } as any)
    })
  }, [])

  const lightboxView = React.useMemo(() => resolveLightboxView(lightbox, state), [lightbox, revision])

  React.useEffect(() => {
    if (!imageGalleryOpen) return
    setImageGalleryLimit(36)
    const root = imageGalleryScrollRef.current
    if (root) root.scrollTop = 0
  }, [imageGalleryOpen, imageGalleryQuery])

  React.useEffect(() => {
    if (!imageGalleryOpen) return
    const slice = imageHistoryFiltered.slice(0, Math.max(0, imageGalleryLimit))
    for (let i = slice.length - 1; i >= 0; i--) {
      const it = slice[i]
      const savedPath = String(it?.savedPath || '').trim()
      if (savedPath) controller.ensureImageHistoryItemLoaded(savedPath)
    }
  }, [imageGalleryOpen, imageGalleryLimit, imageHistoryFiltered, controller])

  useLazyListLimit({
    enabled: imageGalleryOpen,
    total: imageHistoryFiltered.length,
    limit: imageGalleryLimit,
    setLimit: setImageGalleryLimit,
    rootRef: imageGalleryScrollRef,
    sentinelRef: imageGallerySentinelRef,
  })

  const onTopbarPointerDown = (e: React.PointerEvent) => {
    if (e.button !== 0) return
    const t = e.target as any
    if (!t || typeof t.closest !== 'function') return
    if (t.closest('button, a, input, textarea, select, [role="button"], [data-window-controls="true"]')) return
    void host.startDragging()
  }

  const clampBatch = (n: number) => Math.max(1, Math.min(20, Math.floor(n)))
  const nudgeBatch = (delta: number) => {
    const cur = Number.parseInt(String(state.batchCount || '').trim(), 10)
    const base = Number.isFinite(cur) && cur > 0 ? cur : 1
    controller.setBatchCount(String(clampBatch(base + delta)))
  }

  const getActiveRefLibraryFolderId = React.useCallback(() => {
    if (refActiveView.kind !== 'folder') return ''
    return String(refActiveView.folderId || '').trim()
  }, [refActiveView])

  const importClipboardToRefLibrary = React.useCallback(
    (event: ClipboardEvent | React.ClipboardEvent) => {
      if (event.defaultPrevented) return false
      if (!refLibraryOpen || state.refLibrary.busy) return false
      if (isEditablePasteTarget(event.target)) return false
      const files = getClipboardImageFiles(event.clipboardData)
      if (files.length) {
        event.preventDefault()
        void controller.importRefLibraryImagesFromFiles(files, getActiveRefLibraryFolderId())
        return true
      }
      if (!clipboardDataMayContainImage(event.clipboardData)) return false
      event.preventDefault()
      void controller.importClipboardImageToRefLibrary(getActiveRefLibraryFolderId())
      return true
    },
    [controller, getActiveRefLibraryFolderId, refLibraryOpen, state.refLibrary.busy],
  )

  React.useEffect(() => {
    if (!refLibraryOpen) return
    const handlePaste = (event: ClipboardEvent) => {
      importClipboardToRefLibrary(event)
    }
    window.addEventListener('paste', handlePaste)
    return () => window.removeEventListener('paste', handlePaste)
  }, [importClipboardToRefLibrary, refLibraryOpen])

  const onPaste = (e: React.ClipboardEvent) => {
    if (state.loading || state.submitting) return
    const files = getClipboardImageFiles(e.clipboardData)
    if (!files.length) return
    e.preventDefault()
    void controller.importImagesFromFiles(files, 'reference')
  }

  return (
    <ThemeProvider theme={theme}>
      <CssBaseline />

      <WorkspacePanels
        gateway={gateway}
        controller={controller}
        state={state}
        uiMode={uiMode}
        autoSave={autoSave}
        provider={provider}
        providers={providers}
        comfyProviders={comfyProviders}
        promptInputRef={promptInputRef}
        imageIndexText={imageIndexText}
        canImagePrev={canImagePrev}
        canImageNext={canImageNext}
        normalMoreAnchorEl={normalMoreAnchorEl}
        onNormalMoreAnchorChange={setNormalMoreAnchorEl}
        onTopbarPointerDown={onTopbarPointerDown}
        onOpenTaskPopover={setTaskAnchorEl}
        onOpenDebugDialog={() => setDebugDialogOpen(true)}
        onOpenProviderSettings={openProviderSettings}
        onOpenComfyProviderSettings={openComfyProviderSettings}
        onOpenDrawSettings={() => {
          setSettingsTab('draw')
          setSettingsOpen(true)
        }}
        onOpenPromptLib={() => setPromptLibOpen(true)}
        onOpenPromptHistory={() => {
          setPromptHistoryQuery('')
          setPromptHistoryOpen(true)
        }}
        onOpenRefLibrary={() => setRefLibraryOpen(true)}
        onOpenImageGallery={() => {
          setImageGalleryQuery('')
          setImageGalleryOpen(true)
        }}
        onOpenDeleteConfirm={() => setDeleteConfirmOpen(true)}
        onOpenImageDetail={setImageDetailAnchorEl}
        onNudgeBatch={nudgeBatch}
        onPaste={onPaste}
        onOpenRefImagesLightbox={openRefImagesLightbox}
      />

      <SettingsModal
        gateway={gateway}
        controller={controller}
        state={state}
        open={settingsOpen}
        onClose={() => setSettingsOpen(false)}
        settingsTab={settingsTab}
        onSettingsTabChange={setSettingsTab}
        provider={provider}
        providers={providers}
        providerDraft={providerDraft}
        onProviderDraftChange={setProviderDraft}
        providerSortMode={providerSortMode}
        onProviderSortModeChange={setProviderSortMode}
        onMoveProvider={handleProviderMove}
        providerDeleteConfirm={providerDeleteConfirm}
        onProviderDeleteConfirmChange={setProviderDeleteConfirm}
        comfyProvider={comfyProvider}
        comfyProviders={comfyProviders}
        comfyProviderDraft={comfyProviderDraft}
        onComfyDraftChange={(next) => {
          if (comfyProvider) setComfyDraftOverride({ id: comfyProvider.id, draft: next })
        }}
        onResetComfyDraftOverride={() => setComfyDraftOverride(null)}
        comfyProviderSortMode={comfyProviderSortMode}
        onComfyProviderSortModeChange={setComfyProviderSortMode}
        onMoveComfyProvider={handleComfyProviderMove}
        comfyProviderDeleteConfirm={comfyProviderDeleteConfirm}
        onComfyProviderDeleteConfirmChange={setComfyProviderDeleteConfirm}
        drawSettingsDraft={drawSettingsDraft}
        onDrawSettingsDraftChange={setDrawSettingsDraft}
      />

      <PromptDialogs
        gateway={gateway}
        controller={controller}
        state={state}
        promptHistoryOpen={promptHistoryOpen}
        onPromptHistoryOpenChange={setPromptHistoryOpen}
        promptHistoryQuery={promptHistoryQuery}
        onPromptHistoryQueryChange={setPromptHistoryQuery}
        promptHistoryMultiMode={promptHistoryMultiMode}
        onPromptHistoryMultiModeChange={setPromptHistoryMultiMode}
        promptHistorySelectedSet={promptHistorySelectedSet}
        promptHistorySelectedCount={promptHistorySelectedCount}
        onTogglePromptHistorySelected={togglePromptHistorySelected}
        onClearPromptHistorySelection={clearPromptHistorySelection}
        promptHistoryFiltered={promptHistoryFiltered}
        promptHistoryDeleteConfirm={promptHistoryDeleteConfirm}
        onPromptHistoryDeleteConfirmChange={setPromptHistoryDeleteConfirm}
        promptHistoryItemMenu={promptHistoryItemMenu}
        onPromptHistoryItemMenuChange={setPromptHistoryItemMenu}
        promptLibOpen={promptLibOpen}
        onPromptLibOpenChange={setPromptLibOpen}
        promptFolders={promptFolders}
        activePromptFolderId={activePromptFolderId}
        activePromptFolder={activePromptFolder}
        activePrompts={activePrompts}
        promptFolderIds={promptFolderIds}
        activePromptIds={activePromptIds}
        promptFolderSortMode={promptFolderSortMode}
        onPromptFolderSortModeChange={setPromptFolderSortMode}
        promptItemSortMode={promptItemSortMode}
        onPromptItemSortModeChange={setPromptItemSortMode}
        onMovePromptFolder={handlePromptFolderMove}
        onMovePromptItem={handlePromptItemMove}
        promptFolderMenu={promptFolderMenu}
        onPromptFolderMenuChange={setPromptFolderMenu}
        renamePromptFolderDialog={renamePromptFolderDialog}
        onRenamePromptFolderDialogChange={setRenamePromptFolderDialog}
        deletePromptFolderConfirm={deletePromptFolderConfirm}
        onDeletePromptFolderConfirmChange={setDeletePromptFolderConfirm}
        promptItemMenu={promptItemMenu}
        onPromptItemMenuChange={setPromptItemMenu}
        deletePromptConfirm={deletePromptConfirm}
        onDeletePromptConfirmChange={setDeletePromptConfirm}
        addPromptItemDialog={addPromptItemDialog}
        onAddPromptItemDialogChange={setAddPromptItemDialog}
      />

      <OutputGalleryDialog
        gateway={gateway}
        controller={controller}
        state={state}
        autoSave={autoSave}
        deleteConfirmOpen={deleteConfirmOpen}
        onDeleteConfirmOpenChange={setDeleteConfirmOpen}
        imageDetailAnchorEl={imageDetailAnchorEl}
        onCloseImageDetailPopover={() => setImageDetailAnchorEl(null)}
        open={imageGalleryOpen}
        onClose={() => setImageGalleryOpen(false)}
        query={imageGalleryQuery}
        onQueryChange={setImageGalleryQuery}
        multiMode={imageGalleryMultiMode}
        onMultiModeChange={setImageGalleryMultiMode}
        selectedSet={imageGallerySelectedSet}
        selectedCount={imageGallerySelectedCount}
        onToggleSelected={toggleImageGallerySelected}
        onClearSelection={clearImageGallerySelection}
        exporting={imageGalleryExporting}
        onExportingChange={setImageGalleryExporting}
        deleteBatchConfirm={imageGalleryDeleteConfirm}
        onDeleteBatchConfirmChange={setImageGalleryDeleteConfirm}
        filteredItems={imageHistoryFiltered}
        limit={imageGalleryLimit}
        shownCount={imageGalleryShownCount}
        scrollRef={imageGalleryScrollRef}
        sentinelRef={imageGallerySentinelRef}
        onOpenLightbox={openOutputGalleryLightbox}
      />

      <RefLibraryDialog
        gateway={gateway}
        controller={controller}
        state={state}
        open={refLibraryOpen}
        onClose={() => setRefLibraryOpen(false)}
        refActiveView={refActiveView}
        getActiveRefLibraryFolderId={getActiveRefLibraryFolderId}
        refVisiblePathsAll={refVisiblePathsAll}
        refLibraryLimit={refLibraryLimit}
        refLibraryScrollRef={refLibraryScrollRef}
        refLibrarySentinelRef={refLibrarySentinelRef}
        refRootFolderIds={refRootFolderIds}
        refFolderById={refFolderById}
        refChildrenByParent={refChildrenByParent}
        refFolderImageCountById={refFolderImageCountById}
        getRefItemFolderIds={getRefItemFolderIds}
        refFolderExpanded={refFolderExpanded}
        onRefFolderExpandedChange={setRefFolderExpanded}
        refFolderSortMode={refFolderSortMode}
        onRefFolderSortModeChange={setRefFolderSortMode}
        refItemSortMode={refItemSortMode}
        onRefItemSortModeChange={setRefItemSortMode}
        onMoveRefFolder={handleRefFolderMove}
        onMoveRefItem={handleRefItemMove}
        refMultiMode={refMultiMode}
        onRefMultiModeChange={setRefMultiMode}
        refSelectedPaths={refSelectedPaths}
        refSelectedSet={refSelectedSet}
        refSelectedCount={refSelectedCount}
        refLibrarySelectedPathSet={refLibrarySelectedPathSet}
        onToggleRefSelected={toggleRefSelected}
        onClearRefSelection={clearRefSelection}
        refMultiBusy={refMultiBusy}
        onRefMultiBusyChange={setRefMultiBusy}
        refMultiDeleteConfirm={refMultiDeleteConfirm}
        onRefMultiDeleteConfirmChange={setRefMultiDeleteConfirm}
        refLibraryItemMenu={refLibraryItemMenu}
        onRefLibraryItemMenuChange={setRefLibraryItemMenu}
        refFolderMenu={refFolderMenu}
        onRefFolderMenuChange={setRefFolderMenu}
        addRefFolderDialog={addRefFolderDialog}
        onAddRefFolderDialogChange={setAddRefFolderDialog}
        renameRefFolderDialog={renameRefFolderDialog}
        onRenameRefFolderDialogChange={setRenameRefFolderDialog}
        deleteRefFolderConfirm={deleteRefFolderConfirm}
        onDeleteRefFolderConfirmChange={setDeleteRefFolderConfirm}
        assignRefFolderDialog={assignRefFolderDialog}
        onAssignRefFolderDialogChange={setAssignRefFolderDialog}
        onOpenLightbox={openRefLibraryLightbox}
      />

      <TaskAndDebugDialogs
        gateway={gateway}
        controller={controller}
        state={state}
        taskAnchorEl={taskAnchorEl}
        onCloseTaskPopover={() => setTaskAnchorEl(null)}
        taskHistoryOpen={taskHistoryOpen}
        onTaskHistoryOpenChange={setTaskHistoryOpen}
        taskHistoryMenuAnchorEl={taskHistoryMenuAnchorEl}
        onTaskHistoryMenuAnchorChange={setTaskHistoryMenuAnchorEl}
        taskHistoryClearConfirmOpen={taskHistoryClearConfirmOpen}
        onTaskHistoryClearConfirmOpenChange={setTaskHistoryClearConfirmOpen}
        debugDialogOpen={debugDialogOpen}
        onDebugDialogOpenChange={setDebugDialogOpen}
      />

      <ImageLightboxDialog
        open={lightboxView.open}
        src={lightboxView.src}
        loading={lightboxView.loading}
        error={lightboxView.error}
        index={lightboxView.index}
        count={lightboxView.count}
        canPrev={lightboxView.canPrev}
        canNext={lightboxView.canNext}
        onPrev={lightboxPrev}
        onNext={lightboxNext}
        onClose={lightboxClose}
      />
    </ThemeProvider>
  )
}
