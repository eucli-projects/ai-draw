import type {
  AiDrawComfyProvider,
  AiDrawProvider,
  AiDrawSettings,
  RefLibraryFolder,
  RefLibraryIndexV1,
} from '../core/schema'
import type { SortDropPosition } from './controllerTypes'

export function isTaskDone(status: string) {
  return status === 'succeeded' || status === 'failed' || status === 'canceled'
}

export function parseModelsText(text: any) {
  const raw = String(text ?? '')
  const lines = raw.split(/\r?\n/g).map((x) => String(x || '').trim()).filter(Boolean)
  const out: string[] = []
  for (const s of lines) {
    if (!out.includes(s)) out.push(s)
    if (out.length >= 200) break
  }
  return out
}

export function moveArrayItemRelative<T>(items: T[], getKey: (item: T) => string, activeKey: string, overKey: string, position: SortDropPosition) {
  if (!activeKey || !overKey || activeKey === overKey) return items
  const fromIndex = items.findIndex((item) => getKey(item) === activeKey)
  const overIndex = items.findIndex((item) => getKey(item) === overKey)
  if (fromIndex < 0 || overIndex < 0) return items
  const next = items.slice()
  const [moved] = next.splice(fromIndex, 1)
  if (!moved) return items
  let insertIndex = next.findIndex((item) => getKey(item) === overKey)
  if (insertIndex < 0) return items
  if (position === 'after') insertIndex += 1
  next.splice(insertIndex, 0, moved)
  return next
}

export function activeProvider(data: AiDrawSettings | null): AiDrawProvider | null {
  if (!data) return null
  const pid = String(data.activeProviderId || '')
  const ps = Array.isArray(data.providers) ? data.providers : []
  return ps.find((p) => p && p.id === pid) || ps[0] || null
}

export function createDuplicateProviderName(existingProviders: AiDrawProvider[], sourceName: string) {
  const baseName = String(sourceName || '').trim() || '供应商'
  const names = new Set(existingProviders.map((provider) => String(provider.name || '').trim()).filter(Boolean))
  const firstName = `${baseName} 副本`
  if (!names.has(firstName)) return firstName
  let index = 2
  while (names.has(`${baseName} 副本 ${index}`)) index += 1
  return `${baseName} 副本 ${index}`
}

export function activeComfyProvider(data: AiDrawSettings | null): AiDrawComfyProvider | null {
  if (!data) return null
  const pid = String(data.activeComfyProviderId || '')
  const ps = Array.isArray(data.comfyProviders) ? data.comfyProviders : []
  return ps.find((p) => p && p.id === pid) || ps[0] || null
}

export function createDuplicateComfyProviderName(existingProviders: AiDrawComfyProvider[], sourceName: string) {
  const baseName = String(sourceName || '').trim() || 'ComfyUI 供应商'
  const names = new Set(existingProviders.map((provider) => String(provider.name || '').trim()).filter(Boolean))
  const firstName = `${baseName} 副本`
  if (!names.has(firstName)) return firstName
  let index = 2
  while (names.has(`${baseName} 副本 ${index}`)) index += 1
  return `${baseName} 副本 ${index}`
}

export function getRefItemFolderIdsFromIndex(index: RefLibraryIndexV1, path: string) {
  const raw = index.folderIdsByPath?.[path]
  return Array.isArray(raw) ? raw.map((x) => String(x || '').trim()).filter(Boolean) : []
}

export function normalizeImagePaths(paths: string[]) {
  const raw = Array.isArray(paths) ? paths : []
  const uniq: string[] = []
  for (const x of raw) {
    const p = String(x || '').trim()
    if (!p || uniq.includes(p)) continue
    uniq.push(p)
    if (uniq.length >= 5000) break
  }
  return uniq
}

export function readFileAsDataUrl(file: File): Promise<string> {
  return new Promise((resolve, reject) => {
    if (!(file instanceof File)) return reject(new Error('file 无效'))
    const r = new FileReader()
    r.onload = () => resolve(String(r.result || ''))
    r.onerror = () => reject(new Error('读取图片失败'))
    r.readAsDataURL(file)
  })
}

export function computeFolderDescendants(folderId: string, folders: RefLibraryFolder[]) {
  const childrenByParent = new Map<string, string[]>()
  for (const f of folders) {
    const pid = f.parentId || ''
    const arr = childrenByParent.get(pid) || []
    arr.push(f.id)
    childrenByParent.set(pid, arr)
  }
  const out = new Set<string>()
  const stack = [folderId]
  while (stack.length) {
    const cur = stack.pop() || ''
    if (!cur) continue
    const kids = childrenByParent.get(cur) || []
    for (const k of kids) {
      if (out.has(k)) continue
      out.add(k)
      stack.push(k)
    }
  }
  return out
}
