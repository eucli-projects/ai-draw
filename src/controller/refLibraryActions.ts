import {
  defaultRefLibraryIndex,
  normalizeRefLibraryIndex,
  type RefLibraryFolder,
  type RefLibraryIndexV1,
} from '../core/schema'
import { normalizeImageDataUrlOrBase64 } from '../core/images'
import { loadImageFromDataUrl, normalizeSelRect, type PickedImage } from '../core/imageCanvas'
import { id } from '../core/utils'
import {
  computeFolderDescendants,
  getRefItemFolderIdsFromIndex,
  moveArrayItemRelative,
  normalizeImagePaths,
  readFileAsDataUrl,
} from './controllerHelpers'
import {
  MAX_REF_IMAGES,
  MAX_REF_LIBRARY_IMPORT_COUNT,
  type AiDrawControllerState,
  type AiDrawImageImportTarget,
  type ControllerCoreContext,
  type ImportableImage,
  type SortDropPosition,
} from './controllerTypes'

export function createRefLibraryActions(ctx: ControllerCoreContext) {
  const { gateway, state, notify, saveRefLibraryIndex } = ctx
  const { host, clipboard, referenceImages, referenceLibraryIndexStore } = gateway

  function ensureRefLibraryIndexData() {
    if (!state.refLibrary.index) state.refLibrary.index = defaultRefLibraryIndex()
    const d = state.refLibrary.index
    if (!Array.isArray(d.folders)) state.refLibrary.index = defaultRefLibraryIndex()
    const d2 = state.refLibrary.index
    if (!Array.isArray(d2.folders)) d2.folders = []
    if (!d2.folderItemOrderByFolderId || typeof d2.folderItemOrderByFolderId !== 'object') d2.folderItemOrderByFolderId = {}
    if (!d2.activeView || typeof d2.activeView !== 'object') d2.activeView = { kind: 'all', folderId: '' }
    if (String((d2.activeView as any).kind || '') !== 'folder') d2.activeView = { kind: 'all', folderId: '' }
    const activeFolderId = String((d2.activeView as any).folderId || '').trim()
    if (d2.activeView.kind === 'folder' && activeFolderId && d2.folders.some((f) => f.id === activeFolderId)) {
      d2.activeView.folderId = activeFolderId
    } else {
      d2.activeView = { kind: 'all', folderId: '' }
    }
    return d2
  }

  function getOrderedRefFolderPaths(d: RefLibraryIndexV1, folderId: string, allPaths?: string[]) {
    const fid = String(folderId || '').trim()
    if (!fid) return []
    const paths = Array.isArray(allPaths) ? allPaths : state.refLibrary.paths
    const members = paths.filter((p) => getRefItemFolderIdsFromIndex(d, p).includes(fid))
    if (!members.length) return []
    const memberSet = new Set(members)
    const rawOrder = Array.isArray(d.folderItemOrderByFolderId?.[fid]) ? d.folderItemOrderByFolderId[fid] : []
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
  }

  function syncRefFolderItemOrder(d: RefLibraryIndexV1, folderId: string, allPaths?: string[]) {
    const fid = String(folderId || '').trim()
    if (!fid) return
    const ordered = getOrderedRefFolderPaths(d, fid, allPaths)
    if (ordered.length) d.folderItemOrderByFolderId[fid] = ordered
    else delete d.folderItemOrderByFolderId[fid]
  }

  function cleanupRefFolderItemOrder(d: RefLibraryIndexV1, allPaths?: string[]) {
    const paths = Array.isArray(allPaths) ? allPaths : state.refLibrary.paths
    const validFolderIds = new Set(d.folders.map((f) => f.id))
    const raw = d.folderItemOrderByFolderId && typeof d.folderItemOrderByFolderId === 'object' ? d.folderItemOrderByFolderId : {}
    const next: Record<string, string[]> = {}
    for (const folderId of Object.keys(raw)) {
      if (!validFolderIds.has(folderId)) continue
      const ordered = getOrderedRefFolderPaths(d, folderId, paths)
      if (ordered.length) next[folderId] = ordered
    }
    d.folderItemOrderByFolderId = next
  }

  async function loadRefLibraryIndex() {
    if (state.refLibrary.indexLoading) return
    state.refLibrary.indexLoading = true
    notify()
    try {
      const raw = await referenceLibraryIndexStore.read().catch(() => null)
      const loaded = normalizeRefLibraryIndex(raw)
      const cur = ensureRefLibraryIndexData()

      // 只在“当前内存态为空”时，从磁盘补齐，避免加载晚到覆盖用户刚创建的数据。
      if (!cur.folders.length && loaded.folders.length) cur.folders = loaded.folders
      if (!Object.keys(cur.folderIdsByPath || {}).length && Object.keys(loaded.folderIdsByPath || {}).length) {
        cur.folderIdsByPath = loaded.folderIdsByPath
      }
      if (!Object.keys(cur.folderItemOrderByFolderId || {}).length && Object.keys(loaded.folderItemOrderByFolderId || {}).length) {
        cur.folderItemOrderByFolderId = loaded.folderItemOrderByFolderId
      }
      if (cur.activeView.kind === 'all' && loaded.activeView.kind === 'folder') {
        cur.activeView = loaded.activeView
      }
      await saveRefLibraryIndex().catch(() => {})
    } finally {
      state.refLibrary.indexLoading = false
      notify()
    }
  }

  async function setRefLibraryView(view: { kind: 'all' | 'folder'; folderId?: string }) {
    const d = ensureRefLibraryIndexData()
    const kind = view.kind === 'folder' ? 'folder' : 'all'
    const fidRaw = String(view.folderId || '').trim()
    const fid = d.folders.some((f) => f.id === fidRaw) ? fidRaw : ''
    d.activeView = kind === 'folder' && fid ? { kind: 'folder', folderId: fid } : { kind: 'all', folderId: '' }
    notify()
    void saveRefLibraryIndex().catch(() => {})
  }

  async function addRefFolder(name?: string, parentId?: string | null) {
    const d = ensureRefLibraryIndexData()
    const pidRaw = String(parentId ?? '').trim()
    const pid = pidRaw && d.folders.some((f) => f.id === pidRaw) ? pidRaw : null
    const f: RefLibraryFolder = { id: id('rlf'), name: String(name || '').trim() || '收藏夹', parentId: pid, at: Date.now() }
    d.folders.unshift(f)
    d.activeView = { kind: 'folder', folderId: f.id }
    notify()
    void saveRefLibraryIndex().catch(() => {})
  }

  async function renameRefFolder(folderId: string, name: string) {
    const d = ensureRefLibraryIndexData()
    const fid = String(folderId || '').trim()
    const f = d.folders.find((x) => x.id === fid)
    if (!f) return
    f.name = String(name || '').trim() || '收藏夹'
    notify()
    void saveRefLibraryIndex().catch(() => {})
  }

  async function deleteRefFolder(folderId: string) {
    const d = ensureRefLibraryIndexData()
    const fid = String(folderId || '').trim()
    if (!fid) return
    const del = new Set<string>([fid])
    for (const x of computeFolderDescendants(fid, d.folders)) del.add(x)

    d.folders = d.folders.filter((x) => !del.has(x.id))
    const nextMap: Record<string, string[]> = {}
    for (const [p, ids] of Object.entries(d.folderIdsByPath || {})) {
      const keep = (Array.isArray(ids) ? ids : []).filter((x) => !del.has(String(x || '').trim()))
      if (keep.length) nextMap[p] = keep
    }
    d.folderIdsByPath = nextMap
    for (const folderId2 of del) delete d.folderItemOrderByFolderId[folderId2]
    cleanupRefFolderItemOrder(d)

    if (d.activeView.kind === 'folder' && del.has(d.activeView.folderId)) {
      d.activeView = { kind: 'all', folderId: '' }
    }
    notify()
    void saveRefLibraryIndex().catch(() => {})
  }

  async function moveRefFolder(folderId: string, targetFolderId: string, position: SortDropPosition) {
    const d = ensureRefLibraryIndexData()
    const fid = String(folderId || '').trim()
    const targetId = String(targetFolderId || '').trim()
    if (!fid || !targetId || fid === targetId) return
    const source = d.folders.find((x) => x.id === fid)
    const target = d.folders.find((x) => x.id === targetId)
    if (!source || !target) return
    if (String(source.parentId || '') !== String(target.parentId || '')) return
    const next = moveArrayItemRelative(d.folders, (item) => item.id, fid, targetId, position)
    if (next === d.folders) return
    d.folders = next
    notify()
    void saveRefLibraryIndex().catch(() => {})
  }

  async function setRefItemFolderIds(path: string, folderIds: string[]) {
    const d = ensureRefLibraryIndexData()
    const p = String(path || '').trim()
    if (!p) return
    const prevFolderIds = getRefItemFolderIdsFromIndex(d, p)
    const valid = new Set(d.folders.map((x) => x.id))
    const out: string[] = []
    const raw = Array.isArray(folderIds) ? folderIds : []
    for (const x of raw) {
      const fid = String(x || '').trim()
      if (!fid) continue
      if (!valid.has(fid)) continue
      if (!out.includes(fid)) out.push(fid)
      if (out.length >= 50) break
    }
    if (out.length) d.folderIdsByPath[p] = out
    else delete d.folderIdsByPath[p]
    const affected = new Set<string>([...prevFolderIds, ...out])
    for (const folderId2 of affected) syncRefFolderItemOrder(d, folderId2)
    notify()
    void saveRefLibraryIndex().catch(() => {})
  }

  async function moveRefLibraryItemInFolder(folderId: string, path: string, targetPath: string, position: SortDropPosition) {
    const d = ensureRefLibraryIndexData()
    const fid = String(folderId || '').trim()
    const activePath = String(path || '').trim()
    const overPath = String(targetPath || '').trim()
    if (!fid || !activePath || !overPath || activePath === overPath) return
    const ordered = getOrderedRefFolderPaths(d, fid)
    const next = moveArrayItemRelative(ordered, (item) => item, activePath, overPath, position)
    if (next === ordered) return
    d.folderItemOrderByFolderId[fid] = next
    notify()
    void saveRefLibraryIndex().catch(() => {})
  }

  function normalizeImportableImage(image: ImportableImage): PickedImage | null {
    const raw =
      typeof image?.dataUrl === 'string'
        ? image.dataUrl
        : typeof image?.data_url === 'string'
          ? image.data_url
          : typeof image?.base64 === 'string'
            ? image.base64
            : ''
    const u = normalizeImageDataUrlOrBase64(raw)
    return u.startsWith('data:image/') ? { id: id('img'), name: String(image?.name || '图片'), dataUrl: u } : null
  }

  async function setEditImageFromDataUrl(name: string, rawDataUrl: string) {
    const u = normalizeImageDataUrlOrBase64(rawDataUrl)
    if (!u.startsWith('data:image/')) {
      host.toast('图片数据无效（需要 data URL 或 base64）')
      return false
    }

    try {
      const img = await loadImageFromDataUrl(u)
      const w = img.naturalWidth || img.width
      const h = img.naturalHeight || img.height
      state.edit.baseName = String(name || '图片')
      state.edit.baseDataUrl = u
      state.edit.baseW = Number(w) || 0
      state.edit.baseH = Number(h) || 0
      state.edit.sel = null
      state.error = ''
      notify()
      return true
    } catch (e: any) {
      host.toast(`解析图片失败：${String(e?.message || e)}`)
      return false
    }
  }

  async function importNormalizedImages(images: ImportableImage[], target: AiDrawImageImportTarget, options?: { emptyMessage?: string }) {
    const normalized = (Array.isArray(images) ? images : []).map(normalizeImportableImage).filter(Boolean) as PickedImage[]
    if (!normalized.length) {
      if (options?.emptyMessage) host.toast(options.emptyMessage)
      return false
    }

    if (target === 'editBase') {
      const image = normalized[0]
      return setEditImageFromDataUrl(image.name, image.dataUrl)
    }

    const remaining = MAX_REF_IMAGES - (Array.isArray(state.refImages) ? state.refImages.length : 0)
    if (remaining <= 0) {
      host.toast(`参考图最多 ${MAX_REF_IMAGES} 张`)
      return false
    }

    const out = normalized.slice(0, remaining).map((image) => ({ ...image, id: id('ref') }))
    state.refImages = state.refImages.concat(out)
    if (out.length < normalized.length) host.toast(`参考图最多 ${MAX_REF_IMAGES} 张`)
    notify()
    return true
  }

  async function pickRefImages() {
    const remaining = MAX_REF_IMAGES - (Array.isArray(state.refImages) ? state.refImages.length : 0)
    if (remaining <= 0) {
      host.toast(`参考图最多 ${MAX_REF_IMAGES} 张`)
      return
    }
    const picked = await referenceImages.pick(remaining).catch((e: any) => {
      host.toast(`选择图片失败：${String(e?.message || e)}`)
      return []
    })
    await importNormalizedImages(Array.isArray(picked) ? picked : [], 'reference')
  }

  async function importImagesFromFiles(files: File[], target: AiDrawImageImportTarget) {
    const list = Array.isArray(files) ? files : []
    const maxCount = target === 'reference' ? Math.max(0, MAX_REF_IMAGES - (Array.isArray(state.refImages) ? state.refImages.length : 0)) : 1
    if (target === 'reference' && maxCount <= 0) return host.toast(`参考图最多 ${MAX_REF_IMAGES} 张`)

    const out: ImportableImage[] = []
    let skipped = 0
    for (const f of list.slice(0, maxCount)) {
      try {
        const dataUrl = await readFileAsDataUrl(f)
        out.push({ name: String(f?.name || '图片'), dataUrl })
      } catch {
        skipped += 1
      }
    }
    const emptyMessage = skipped > 0 ? '读取图片文件失败' : '未识别到图片'
    await importNormalizedImages(out, target, { emptyMessage })
  }

  async function importClipboardImageAsEditBase() {
    const image = await clipboard.readImage()
    const ok = await importNormalizedImages(image ? [image] : [], 'editBase', { emptyMessage: '剪贴板里没有图片' })
    if (ok) host.toast('已粘贴为底图')
  }

  async function pickEditImage() {
    const picked = await referenceImages.pick(1).catch((e: any) => {
      host.toast(`选择图片失败：${String(e?.message || e)}`)
      return []
    })
    await importNormalizedImages(Array.isArray(picked) ? picked : [], 'editBase')
  }

  function clearEditImage() {
    state.edit.baseName = ''
    state.edit.baseDataUrl = ''
    state.edit.baseW = 0
    state.edit.baseH = 0
    state.edit.sel = null
    state.error = ''
    notify()
  }

  function setEditSelection(sel: { x: number; y: number; w: number; h: number } | null) {
    state.edit.sel = sel ? normalizeSelRect(sel) : null
    notify()
  }

  async function runRefLibraryImport(task: () => Promise<boolean>) {
    if (state.refLibrary.busy) return false
    state.refLibrary.busy = true
    notify()
    try {
      return await task()
    } finally {
      state.refLibrary.busy = false
      notify()
    }
  }

  async function refreshRefLibrary() {
    if (state.refLibrary.loading) return
    state.refLibrary.loading = true
    notify()
    try {
      const paths = await referenceImages.list().catch(() => [])
      const list = (Array.isArray(paths) ? paths : []).map((x) => String(x || '').trim()).filter(Boolean)
      state.refLibrary.paths = list
      // 清理已不存在的缓存，避免无限增长
      const next: AiDrawControllerState['refLibrary']['itemsByPath'] = {}
      for (const p of list) {
        next[p] = state.refLibrary.itemsByPath[p] || { dataUrl: '', loading: false, error: '' }
      }
      state.refLibrary.itemsByPath = next

      const idx = state.refLibrary.index
      if (idx && idx.folderIdsByPath && typeof idx.folderIdsByPath === 'object') {
        let changed = false
        for (const k of Object.keys(idx.folderIdsByPath)) {
          if (!list.includes(k)) {
            delete idx.folderIdsByPath[k]
            changed = true
          }
        }
        const before = JSON.stringify(idx.folderItemOrderByFolderId || {})
        cleanupRefFolderItemOrder(idx, list)
        if (before !== JSON.stringify(idx.folderItemOrderByFolderId || {})) changed = true
        if (changed) void saveRefLibraryIndex().catch(() => {})
      }
    } finally {
      state.refLibrary.loading = false
      notify()
    }
  }

  function ensureRefLibraryItemLoaded(path: string) {
    const p = String(path || '').trim()
    if (!p) return
    const slot = state.refLibrary.itemsByPath[p] || (state.refLibrary.itemsByPath[p] = { dataUrl: '', loading: false, error: '' })
    if (slot.dataUrl) return
    if (slot.loading) return
    slot.loading = true
    slot.error = ''
    notify()

    void Promise.resolve()
      .then(async () => {
        const dataUrl = await referenceImages.read(p).catch(() => '')
        const u = normalizeImageDataUrlOrBase64(dataUrl)
        if (!u.startsWith('data:image/')) throw new Error('图片数据无效')
        slot.dataUrl = u
      })
      .catch((e: any) => {
        slot.error = String(e?.message || e || '加载失败')
      })
      .finally(() => {
        slot.loading = false
        notify()
      })
  }

  function getRefLibraryImportFolderId(folderId?: string) {
    const fid = String(folderId || '').trim()
    if (!fid) return ''
    const d = ensureRefLibraryIndexData()
    return d.folders.some((f) => f.id === fid) ? fid : ''
  }

  async function addRefLibraryPathsToFolder(paths: string[], folderId?: string) {
    const fid = getRefLibraryImportFolderId(folderId)
    if (!fid) return false
    const d = ensureRefLibraryIndexData()
    const uniq = normalizeImagePaths(paths)
    if (!uniq.length) return false

    let changed = false
    for (const p of uniq) {
      const cur = getRefItemFolderIdsFromIndex(d, p)
      if (cur.includes(fid)) continue
      d.folderIdsByPath[p] = cur.concat([fid]).slice(0, 50)
      changed = true
    }
    if (!changed) return false

    const existingOrder = getOrderedRefFolderPaths(d, fid)
    d.folderItemOrderByFolderId[fid] = uniq.concat(existingOrder.filter((p) => !uniq.includes(p)))
    await saveRefLibraryIndex().catch(() => {})
    return true
  }

  async function saveImportableImagesToRefLibrary(images: ImportableImage[], options?: { folderId?: string; emptyMessage?: string }) {
    const normalized = (Array.isArray(images) ? images : []).map(normalizeImportableImage).filter(Boolean) as PickedImage[]
    if (!normalized.length) {
      if (options?.emptyMessage) host.toast(options.emptyMessage)
      return false
    }

    const folderId = getRefLibraryImportFolderId(options?.folderId)
    const list = normalized.slice(0, MAX_REF_LIBRARY_IMPORT_COUNT)
    const truncated = Math.max(0, normalized.length - list.length)
    const savedPaths: string[] = []
    let ok = 0
    let failed = 0
    let firstError = ''

    for (const image of list) {
      try {
        const savedPath = await referenceImages.saveBase64(image.dataUrl)
        if (savedPath) {
          ok++
          savedPaths.push(savedPath)
          state.refLibrary.itemsByPath[savedPath] = { dataUrl: image.dataUrl, loading: false, error: '' }
        } else {
          failed++
        }
      } catch (e: any) {
        failed++
        if (!firstError) firstError = String(e?.message || e || 'unknown')
      }
    }

    if (savedPaths.length) await addRefLibraryPathsToFolder(savedPaths, folderId)

    const importedText = folderId ? `已导入 ${ok} 张并收藏到当前收藏夹` : `已导入 ${ok} 张到参考图库`
    const limitText = truncated ? `（单次最多 ${MAX_REF_LIBRARY_IMPORT_COUNT} 张）` : ''
    if (ok && failed) host.toast(`${importedText}，失败 ${failed} 张${firstError ? `：${firstError}` : ''}${limitText}`)
    else if (ok) host.toast(`${importedText}${limitText}`)
    else if (failed) host.toast(`导入失败：${firstError || '请稍后重试'}`)

    await refreshRefLibrary()
    return ok > 0
  }

  async function importRefLibraryFromPicker(folderId?: string) {
    await runRefLibraryImport(async () => {
      const picked = await referenceImages.pick(MAX_REF_LIBRARY_IMPORT_COUNT).catch((e: any) => {
        host.toast(`选择图片失败：${String(e?.message || e)}`)
        return []
      })
      return saveImportableImagesToRefLibrary(Array.isArray(picked) ? picked : [], { folderId })
    })
  }

  async function importRefLibraryImagesFromFiles(files: File[], folderId?: string) {
    await runRefLibraryImport(async () => {
      const list = Array.isArray(files) ? files.slice(0, MAX_REF_LIBRARY_IMPORT_COUNT) : []
      const out: ImportableImage[] = []
      let skipped = 0
      for (const f of list) {
        const type = String((f as any)?.type || '')
        if (type && !type.startsWith('image/')) continue
        try {
          const dataUrl = await readFileAsDataUrl(f)
          out.push({ name: String(f?.name || '图片'), dataUrl })
        } catch {
          skipped += 1
        }
      }
      const emptyMessage = skipped > 0 ? '读取图片文件失败' : '未识别到图片'
      return saveImportableImagesToRefLibrary(out, { folderId, emptyMessage })
    })
  }

  async function importClipboardImageToRefLibrary(folderId?: string) {
    await runRefLibraryImport(async () => {
      let image: ImportableImage | null = null
      try {
        image = await clipboard.readImage()
      } catch (e: any) {
        host.toast(`读取剪贴板图片失败：${String(e?.message || e)}`)
        return false
      }
      return saveImportableImagesToRefLibrary(image ? [image] : [], { folderId, emptyMessage: '剪贴板里没有图片' })
    })
  }

  async function deleteRefLibraryItems(paths: string[]) {
    const raw = Array.isArray(paths) ? paths : []
    const uniq: string[] = []
    for (const x of raw) {
      const p = String(x || '').trim()
      if (!p) continue
      if (!uniq.includes(p)) uniq.push(p)
      if (uniq.length >= 5000) break
    }
    if (!uniq.length) return

    let ok = 0
    let failed = 0
    let firstError = ''

    for (const p of uniq) {
      let success = true
      await referenceImages.delete(p).catch((e: any) => {
        success = false
        failed++
        if (!firstError) firstError = String(e?.message || e || 'unknown')
      })
      if (success) ok++
    }

    const idx = state.refLibrary.index
    let changed = false
    if (idx?.folderIdsByPath) {
      for (const p of uniq) {
        if (!Object.prototype.hasOwnProperty.call(idx.folderIdsByPath, p)) continue
        delete idx.folderIdsByPath[p]
        changed = true
      }
    }
    if (idx) {
      const before = JSON.stringify(idx.folderItemOrderByFolderId || {})
      cleanupRefFolderItemOrder(idx)
      if (before !== JSON.stringify(idx.folderItemOrderByFolderId || {})) changed = true
    }
    if (changed) void saveRefLibraryIndex().catch(() => {})

    const batch = uniq.length > 1
    if (ok && failed) host.toast(`已删除 ${ok} 张，失败 ${failed} 张${firstError ? `：${firstError}` : ''}`)
    else if (ok && batch) host.toast(`已删除 ${ok} 张`)
    else if (failed) host.toast(`删除失败：${firstError || '请稍后重试'}`)

    await refreshRefLibrary()
  }

  async function deleteRefLibraryItem(path: string) {
    await deleteRefLibraryItems([path])
  }

  function removeRefImagesBySourcePath(path: string) {
    const p = String(path || '').trim()
    if (!p) return false
    const next = state.refImages.filter((x) => String((x as any)?.sourcePath || '').trim() !== p)
    if (next.length === state.refImages.length) return false
    state.refImages = next
    return true
  }

  async function addRefImageFromLibrary(path: string) {
    const p = String(path || '').trim()
    if (!p) return
    if (removeRefImagesBySourcePath(p)) {
      notify()
      return
    }
    if (state.refImages.length >= MAX_REF_IMAGES) return host.toast(`参考图最多 ${MAX_REF_IMAGES} 张`)
    const name = p.split(/[\\/]/).pop() || p
    const slot = state.refLibrary.itemsByPath[p]
    if (slot && slot.dataUrl) {
      state.refImages = state.refImages.concat([{ id: id('ref'), name, dataUrl: slot.dataUrl, sourcePath: p }]).slice(0, MAX_REF_IMAGES)
      notify()
      return
    }
    const dataUrl = await referenceImages.read(p).catch(() => '')
    const u = normalizeImageDataUrlOrBase64(dataUrl)
    if (!u.startsWith('data:image/')) return host.toast('图片数据无效')
    state.refLibrary.itemsByPath[p] = { dataUrl: u, loading: false, error: '' }
    state.refImages = state.refImages.concat([{ id: id('ref'), name, dataUrl: u, sourcePath: p }]).slice(0, MAX_REF_IMAGES)
    notify()
  }

  return {
    loadRefLibraryIndex,
    setRefLibraryView,
    addRefFolder,
    renameRefFolder,
    deleteRefFolder,
    moveRefFolder,
    setRefItemFolderIds,
    moveRefLibraryItemInFolder,
    pickRefImages,
    importImagesFromFiles,
    importClipboardImageAsEditBase,
    pickEditImage,
    clearEditImage,
    setEditSelection,
    refreshRefLibrary,
    ensureRefLibraryItemLoaded,
    importRefLibraryFromPicker,
    importRefLibraryImagesFromFiles,
    importClipboardImageToRefLibrary,
    deleteRefLibraryItem,
    deleteRefLibraryItems,
    addRefImageFromLibrary,
  }
}
