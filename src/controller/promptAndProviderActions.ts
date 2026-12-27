import {
  defaultPromptLibrary,
  defaultProvider,
  normalizePromptHistory,
  normalizePromptHistoryLimit,
  normalizePromptLibrary,
  normalizeRequestTimeoutSec,
  normalizeSettings,
  normalizeUiMode,
  type AiDrawProvider,
  type AiDrawSettings,
  type PromptLibraryFolder,
  type PromptLibraryPrompt,
  type UiMode,
} from '../core/schema'
import { id } from '../core/utils'
import { normalizeTaskHistory, normalizeTaskHistoryLimit } from '../core/taskHistory'
import { createDuplicateProviderName, moveArrayItemRelative, parseModelsText } from './controllerHelpers'
import type { ControllerCoreContext, SortDropPosition } from './controllerTypes'

export type PromptAndProviderActionsDeps = {
  saveTaskHistory: () => Promise<void>
}

export function createPromptAndProviderActions(ctx: ControllerCoreContext, deps: PromptAndProviderActionsDeps) {
  const { gateway, state, notify, saveSettings, savePromptLibrary } = ctx
  const { host, promptLibraryStore } = gateway

  function syncPromptHistoryToData(persist: boolean) {
    if (!state.data) return
    state.data.promptHistory = state.promptHistory.slice()
    if (!persist) return
    void saveSettings().catch(() => {})
  }

  function addPromptHistory(text: string) {
    const raw = String(text || '').trim()
    if (!raw) return
    const existed = state.promptHistory.indexOf(raw)
    if (existed >= 0) state.promptHistory.splice(existed, 1)
    state.promptHistory.push(raw)
    state.promptHistoryIndex = -1
    state.promptHistoryDraft = ''

    const limit = normalizePromptHistoryLimit(state.data?.promptHistoryLimit)
    if (state.promptHistory.length > limit) {
      state.promptHistory = state.promptHistory.slice(state.promptHistory.length - limit)
      state.promptHistoryIndex = -1
      state.promptHistoryDraft = ''
    }

    syncPromptHistoryToData(true)
  }

  async function deletePromptHistoryItems(texts: string[]) {
    const raw = Array.isArray(texts) ? texts : []
    const del = new Set<string>()
    for (const t of raw) {
      const s = String(t || '').trim()
      if (s) del.add(s)
      if (del.size >= 500) break
    }
    if (!del.size) return

    state.promptHistory = state.promptHistory.filter((x) => !del.has(String(x || '').trim()))
    state.promptHistoryIndex = -1
    state.promptHistoryDraft = ''
    syncPromptHistoryToData(true)
    notify()
  }

  async function deletePromptHistoryItem(text: string) {
    const s = String(text || '').trim()
    if (!s) return
    await deletePromptHistoryItems([s])
  }

  function canSwitchPromptPrev() {
    if (!state.promptHistory.length) return false
    return state.promptHistoryIndex === -1 || state.promptHistoryIndex > 0
  }

  function canSwitchPromptNext() {
    if (!state.promptHistory.length) return false
    if (state.promptHistoryIndex === -1) return false
    if (state.promptHistoryIndex < state.promptHistory.length - 1) return true
    const draft = String(state.promptHistoryDraft || '').trim()
    const latest = String(state.promptHistory[state.promptHistory.length - 1] || '').trim()
    return draft !== latest
  }

  function switchPromptHistory(direction: -1 | 1) {
    if (direction < 0 && !canSwitchPromptPrev()) return
    if (direction > 0 && !canSwitchPromptNext()) return
    if (!state.promptHistory.length) return
    const step = direction < 0 ? -1 : 1

    if (step < 0 && state.promptHistoryIndex === -1) {
      state.promptHistoryDraft = String(state.prompt || '')
      state.promptHistoryIndex = state.promptHistory.length - 1
      state.prompt = String(state.promptHistory[state.promptHistoryIndex] || '')
      notify()
      return
    }

    if (step > 0 && state.promptHistoryIndex === -1) return

    const next = state.promptHistoryIndex + step
    if (next >= state.promptHistory.length) {
      const draft = String(state.promptHistoryDraft || '').trim()
      const latest = String(state.promptHistory[state.promptHistory.length - 1] || '').trim()
      if (draft && draft === latest) {
        state.promptHistoryIndex = state.promptHistory.length - 1
        state.prompt = String(state.promptHistory[state.promptHistoryIndex] || '')
        notify()
        return
      }
      state.promptHistoryIndex = -1
      state.prompt = state.promptHistoryDraft
      state.promptHistoryDraft = ''
      notify()
      return
    }

    if (next < 0) return
    state.promptHistoryIndex = next
    state.prompt = String(state.promptHistory[next] || '')
    notify()
  }

  async function setUiMode(mode: UiMode) {
    if (!state.data) return
    state.data.uiMode = mode
    state.uiMode = mode
    await saveSettings().catch(() => {})
    notify()
  }

  async function saveDrawSettings(
    patch: Partial<Pick<AiDrawSettings, 'autoSave' | 'shrinkRefImages' | 'debugMode' | 'promptHistoryLimit' | 'taskHistoryLimit' | 'requestTimeoutSec'>>,
  ) {
    if (!state.data) return
    if (typeof patch.autoSave === 'boolean') state.data.autoSave = patch.autoSave
    if (typeof patch.shrinkRefImages === 'boolean') state.data.shrinkRefImages = patch.shrinkRefImages
    if (typeof patch.debugMode === 'boolean') state.data.debugMode = patch.debugMode
    if (patch.promptHistoryLimit != null) state.data.promptHistoryLimit = normalizePromptHistoryLimit(patch.promptHistoryLimit)
    if (patch.taskHistoryLimit != null) state.data.taskHistoryLimit = normalizeTaskHistoryLimit(patch.taskHistoryLimit)
    if (patch.requestTimeoutSec != null) state.data.requestTimeoutSec = normalizeRequestTimeoutSec(patch.requestTimeoutSec)
    state.promptHistory = normalizePromptHistory(state.data.promptHistory, state.data.promptHistoryLimit)
    state.taskHistory = normalizeTaskHistory(state.taskHistory, state.data.taskHistoryLimit)
    state.promptHistoryIndex = -1
    state.promptHistoryDraft = ''
    await saveSettings()
    await deps.saveTaskHistory().catch(() => {})
    notify()
  }

  async function clearPromptHistory() {
    state.promptHistory = []
    state.promptHistoryIndex = -1
    state.promptHistoryDraft = ''
    syncPromptHistoryToData(true)
    notify()
  }

  async function setActiveProviderId(providerId: string) {
    if (!state.data) return
    const pid = String(providerId || '').trim()
    if (!pid) return
    if (!state.data.providers.some((x) => x.id === pid)) return
    state.data.activeProviderId = pid
    await saveSettings().catch(() => {})
    notify()
  }

  async function addProvider() {
    if (!state.data) return
    const p = defaultProvider()
    state.data.providers.unshift(p)
    state.data.activeProviderId = p.id
    await saveSettings().catch(() => {})
    notify()
  }

  async function duplicateProvider(providerId: string, next?: Partial<AiDrawProvider> & { modelsText?: string }) {
    if (!state.data) return
    const pid = String(providerId || '').trim()
    if (!pid) return
    const sourceIndex = state.data.providers.findIndex((x) => x.id === pid)
    if (sourceIndex < 0) return
    const source = state.data.providers[sourceIndex]
    if (!source) return

    const patch: any = { ...(next || {}) }
    if (typeof patch.modelsText === 'string') {
      patch.models = parseModelsText(patch.modelsText)
      delete patch.modelsText
    }

    const duplicate = {
      ...source,
      ...patch,
      id: defaultProvider().id,
      name: createDuplicateProviderName(state.data.providers, String((patch as any).name || source.name || '供应商')),
    }
    const normalizedDuplicate = normalizeSettings({
      ...state.data,
      providers: [duplicate],
      activeProviderId: duplicate.id,
    }).providers[0]
    if (!normalizedDuplicate) return

    const nextProviders = state.data.providers.slice()
    nextProviders.splice(sourceIndex + 1, 0, normalizedDuplicate)
    state.data.providers = nextProviders
    state.data.activeProviderId = normalizedDuplicate.id
    await saveSettings().catch(() => {})
    notify()
  }

  async function deleteProvider(providerId: string) {
    if (!state.data) return
    if (state.data.providers.length <= 1) {
      host.toast('至少保留一个供应商')
      return
    }
    const pid = String(providerId || '').trim()
    if (!pid) return
    state.data.providers = state.data.providers.filter((x) => x.id !== pid)
    if (!state.data.providers.length) state.data.providers = [defaultProvider()]
    if (!state.data.providers.some((x) => x.id === state.data!.activeProviderId)) {
      state.data.activeProviderId = state.data.providers[0].id
    }
    await saveSettings().catch(() => {})
    notify()
  }

  async function moveProvider(providerId: string, targetProviderId: string, position: SortDropPosition) {
    if (!state.data) return
    const pid = String(providerId || '').trim()
    const targetId = String(targetProviderId || '').trim()
    if (!pid || !targetId || pid === targetId) return
    const next = moveArrayItemRelative(state.data.providers, (item) => item.id, pid, targetId, position)
    if (next === state.data.providers) return
    state.data.providers = next
    await saveSettings().catch(() => {})
    notify()
  }

  async function saveProvider(providerId: string, next: Partial<AiDrawProvider> & { modelsText?: string }) {
    if (!state.data) return
    const pid = String(providerId || '').trim()
    if (!pid) return
    const p = state.data.providers.find((x) => x.id === pid)
    if (!p) return

    const patch: any = { ...next }
    if (typeof (next as any).modelsText === 'string') {
      patch.models = parseModelsText((next as any).modelsText)
      delete patch.modelsText
    }

    const merged = { ...p, ...patch }
    const normalized = normalizeSettings({ ...state.data, providers: state.data.providers.map((x) => (x.id === pid ? merged : x)) })
    state.data = normalized
    state.uiMode = normalizeUiMode(state.data.uiMode)
    await saveSettings()
    notify()
  }

  async function loadPromptLibrary() {
    state.promptLib.loading = true
    notify()
    const raw = await promptLibraryStore.read().catch(() => null)
    state.promptLib.data = normalizePromptLibrary(raw)
    state.promptLib.loading = false
    await savePromptLibrary().catch(() => {})
    notify()
  }

  function ensurePromptLibraryData() {
    if (!state.promptLib.data) state.promptLib.data = defaultPromptLibrary()
    const d = state.promptLib.data
    if (!Array.isArray(d.folders) || !d.folders.length) state.promptLib.data = defaultPromptLibrary()
    const d2 = state.promptLib.data
    if (!d2.activeFolderId) d2.activeFolderId = d2.folders[0].id
    return d2
  }

  async function setActivePromptFolderId(folderId: string) {
    const d = ensurePromptLibraryData()
    const fid = String(folderId || '').trim()
    if (!fid) return
    if (!d.folders.some((f) => f.id === fid)) return
    d.activeFolderId = fid
    await savePromptLibrary().catch(() => {})
    notify()
  }

  async function addPromptFolder(name?: string) {
    const d = ensurePromptLibraryData()
    const f: PromptLibraryFolder = { id: id('plf'), name: String(name || '').trim() || '收藏夹', prompts: [] }
    d.folders.unshift(f)
    d.activeFolderId = f.id
    await savePromptLibrary().catch(() => {})
    notify()
  }

  async function renamePromptFolder(folderId: string, name: string) {
    const d = ensurePromptLibraryData()
    const fid = String(folderId || '').trim()
    const f = d.folders.find((x) => x.id === fid)
    if (!f) return
    f.name = String(name || '').trim() || '收藏夹'
    await savePromptLibrary().catch(() => {})
    notify()
  }

  async function deletePromptFolder(folderId: string) {
    const d = ensurePromptLibraryData()
    if (d.folders.length <= 1) return host.toast('至少保留一个收藏夹')
    const fid = String(folderId || '').trim()
    d.folders = d.folders.filter((x) => x.id !== fid)
    if (!d.folders.length) d.folders = defaultPromptLibrary().folders
    if (!d.folders.some((x) => x.id === d.activeFolderId)) d.activeFolderId = d.folders[0].id
    await savePromptLibrary().catch(() => {})
    notify()
  }

  async function movePromptFolder(folderId: string, targetFolderId: string, position: SortDropPosition) {
    const d = ensurePromptLibraryData()
    const fid = String(folderId || '').trim()
    const targetId = String(targetFolderId || '').trim()
    if (!fid || !targetId || fid === targetId) return
    const next = moveArrayItemRelative(d.folders, (item) => item.id, fid, targetId, position)
    if (next === d.folders) return
    d.folders = next
    await savePromptLibrary().catch(() => {})
    notify()
  }

  async function addPromptToActiveFolder(text: string) {
    const d = ensurePromptLibraryData()
    const raw = String(text || '').trim()
    if (!raw) return
    const fid = String(d.activeFolderId || '').trim()
    const f = d.folders.find((x) => x.id === fid) || d.folders[0]
    if (!f) return
    const p: PromptLibraryPrompt = { id: id('plp'), text: raw, at: Date.now() }
    f.prompts.unshift(p)
    f.prompts = f.prompts.slice(0, 200)
    await savePromptLibrary().catch(() => {})
    notify()
  }

  async function deletePrompt(folderId: string, promptId: string) {
    const d = ensurePromptLibraryData()
    const fid = String(folderId || '').trim()
    const pid = String(promptId || '').trim()
    const f = d.folders.find((x) => x.id === fid)
    if (!f) return
    f.prompts = f.prompts.filter((p) => p.id !== pid)
    await savePromptLibrary().catch(() => {})
    notify()
  }

  async function movePrompt(folderId: string, promptId: string, targetPromptId: string, position: SortDropPosition) {
    const d = ensurePromptLibraryData()
    const fid = String(folderId || '').trim()
    const pid = String(promptId || '').trim()
    const targetId = String(targetPromptId || '').trim()
    if (!fid || !pid || !targetId || pid === targetId) return
    const f = d.folders.find((x) => x.id === fid)
    if (!f) return
    const next = moveArrayItemRelative(f.prompts, (item) => item.id, pid, targetId, position)
    if (next === f.prompts) return
    f.prompts = next
    await savePromptLibrary().catch(() => {})
    notify()
  }

  function usePromptText(text: string) {
    const raw = String(text || '')
    state.prompt = raw
    notify()
  }

  return {
    addPromptHistory,
    deletePromptHistoryItem,
    deletePromptHistoryItems,
    switchPromptHistory,
    setUiMode,
    saveDrawSettings,
    clearPromptHistory,
    setActiveProviderId,
    addProvider,
    duplicateProvider,
    deleteProvider,
    moveProvider,
    saveProvider,
    loadPromptLibrary,
    setActivePromptFolderId,
    addPromptFolder,
    renamePromptFolder,
    deletePromptFolder,
    movePromptFolder,
    addPromptToActiveFolder,
    deletePrompt,
    movePrompt,
    usePromptText,
  }
}
