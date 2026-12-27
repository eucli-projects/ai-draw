import type { AiDrawComfyProvider, AiDrawProvider } from '../../core/schema'
import type { AiDrawTaskHistoryItem } from '../../core/taskHistory'
import type { AiDrawControllerState } from '../../controller/createController'

export type LightboxState =
  | { open: false }
  | { open: true; kind: 'refImages'; ids: string[]; index: number }
  | { open: true; kind: 'refLibrary'; paths: string[]; index: number }
  | { open: true; kind: 'outputGallery'; paths: string[]; index: number }

export function resolveLightboxView(lightbox: LightboxState, state: AiDrawControllerState) {
  if (!lightbox.open) {
    return { open: false as const, src: '', loading: false, error: '', index: 0, count: 0, canPrev: false, canNext: false }
  }

  const index = Math.max(0, Math.floor(Number(lightbox.index) || 0))
  const list = lightbox.kind === 'refImages' ? lightbox.ids : lightbox.paths
  const count = Array.isArray(list) ? list.length : 0
  const canPrev = index > 0
  const canNext = index >= 0 && index < count - 1
  let src = ''
  let loading = false
  let error = ''

  if (lightbox.kind === 'refImages') {
    const id0 = String(lightbox.ids[index] || '').trim()
    const it = (Array.isArray(state.refImages) ? state.refImages : []).find((x) => String((x as any)?.id || '').trim() === id0) as any
    src = String(it?.dataUrl || '').trim()
  } else if (lightbox.kind === 'refLibrary') {
    const p = String(lightbox.paths[index] || '').trim()
    const slot = (state.refLibrary.itemsByPath as any)?.[p] || { dataUrl: '', loading: false, error: '' }
    src = String(slot?.dataUrl || '').trim()
    loading = !!slot?.loading
    error = String(slot?.error || '').trim()
  } else {
    const p = String(lightbox.paths[index] || '').trim()
    const it = (Array.isArray(state.imageHistory) ? state.imageHistory : []).find((x) => String((x?.savedPath) || '').trim() === p) as any
    src = String(it?.dataUrl || '').trim()
    loading = !!it?.loading
    error = String(it?.error || '').trim()
  }

  return { open: true as const, src, loading, error, index, count, canPrev, canNext }
}

export type SettingsTab = 'provider' | 'comfyui' | 'draw' | 'external'
export type AiDrawRuntimeCommand = { id: string; seq: number }

export function isImageFile(file: File) {
  const type = String((file as any)?.type || '').toLowerCase()
  const name = String((file as any)?.name || '').toLowerCase()
  return type.startsWith('image/') || /\.(png|jpe?g|webp|gif|bmp|avif|heic|heif)$/.test(name)
}

export function getClipboardImageFiles(data: DataTransfer | null | undefined) {
  const out: File[] = []
  const seen = new Set<string>()
  const push = (file: File | null | undefined) => {
    if (!file || !isImageFile(file)) return
    const key = [file.name || '', file.type || '', file.size || 0, file.lastModified || 0].join('\u0000')
    if (seen.has(key)) return
    seen.add(key)
    out.push(file)
  }

  for (const file of data?.files ? Array.from(data.files) : []) push(file)
  if (out.length) return out

  for (const item of data?.items ? Array.from(data.items) : []) {
    if (!item || item.kind !== 'file') continue
    const type = String(item.type || '')
    if (type && !type.startsWith('image/')) continue
    push(item.getAsFile?.())
    if (out.length) break
  }
  return out
}

export function clipboardDataMayContainImage(data: DataTransfer | null | undefined) {
  if (!data) return true
  if (getClipboardImageFiles(data).length) return true
  return (data.types ? Array.from(data.types) : []).some((type) => String(type || '').toLowerCase().startsWith('image/'))
}

export function isEditablePasteTarget(target: EventTarget | null) {
  const el = target as HTMLElement | null
  if (!el || typeof el.closest !== 'function') return false
  return !!el.closest('input, textarea, [contenteditable=""], [contenteditable="true"], [contenteditable="plaintext-only"]')
}

export function activeProviderFromState(data: any): AiDrawProvider | null {
  if (!data) return null
  const pid = String(data.activeProviderId || '')
  const ps = Array.isArray(data.providers) ? data.providers : []
  return ps.find((p: any) => p && p.id === pid) || ps[0] || null
}

export function activeComfyProviderFromState(data: any): AiDrawComfyProvider | null {
  if (!data) return null
  const pid = String(data.activeComfyProviderId || '')
  const ps = Array.isArray(data.comfyProviders) ? data.comfyProviders : []
  return ps.find((p: any) => p && p.id === pid) || ps[0] || null
}

export function formatDateTime(ts: number) {
  if (!Number.isFinite(ts) || ts <= 0) return '-'
  const d = new Date(ts)
  const pad = (n: number) => String(n).padStart(2, '0')
  return `${d.getFullYear()}-${pad(d.getMonth() + 1)}-${pad(d.getDate())} ${pad(d.getHours())}:${pad(d.getMinutes())}:${pad(d.getSeconds())}`
}

export function taskHistoryStatusLabel(item: AiDrawTaskHistoryItem) {
  if (item.success === true) return '成功'
  if (item.status === 'failed') return '失败'
  if (item.status === 'canceled') return '已取消'
  if (item.status === 'canceling') return '取消中'
  return '进行中'
}
