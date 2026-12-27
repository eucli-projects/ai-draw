import {
  DEFAULT_REQUEST_TIMEOUT_SEC,
  normalizeRequestTimeoutSec,
  resolveModel,
  type UiMode,
} from '../core/schema'
import {
  compositePatchToBase,
  cropDataUrlByPixels,
  selRectToPixels,
  shrinkRefImageDataUrl,
} from '../core/imageCanvas'
import { isHttpBaseUrl, normalizeBatchCount, trimSlash } from '../core/utils'
import { formatAiDrawError } from '../core/errorFormat'
import {
  normalizeTaskHistory,
  normalizeTaskHistoryStatus,
  taskHistorySuccessFromStatus,
  type AiDrawTaskHistoryItem,
} from '../core/taskHistory'
import { activeProvider, isTaskDone, normalizeImagePaths } from './controllerHelpers'
import {
  MAX_BATCH_COUNT,
  MAX_REF_IMAGES,
  REF_SHRINK_IF_OVER_BYTES,
  REF_SHRINK_MAX_DIMENSION,
  type AiDrawDebugRecord,
  type AiDrawTaskItem,
  type ControllerCoreContext,
} from './controllerTypes'

export type GenerationActionsDeps = {
  addPromptHistory: (text: string) => void
  clearImageThumbQueue: () => void
  enqueueImageThumb: (savedPath: string) => void
}

export function createGenerationActions(ctx: ControllerCoreContext, deps: GenerationActionsDeps) {
  const { gateway, state, notify, saveSettings } = ctx
  const { host, clipboard, taskHistoryStore, outputImages, generation } = gateway

  const localEditContextByTaskId = new Map<string, { baseDataUrl: string; selPx: { x: number; y: number; w: number; h: number } }>()
  let taskPolling = false

  function activeProviderSnapshot() {
    const provider = activeProvider(state.data)
    return {
      providerId: String(provider?.id || '').trim(),
      providerName: String(provider?.name || '').trim(),
      model: resolveModel(provider),
    }
  }

  async function saveTaskHistory() {
    const limit = state.data?.taskHistoryLimit
    state.taskHistory = normalizeTaskHistory(state.taskHistory, limit)
    await taskHistoryStore.write(state.taskHistory)
  }

  function updateTaskHistoryInMemory(next: AiDrawTaskHistoryItem) {
    const itemId = String(next.id || '').trim()
    if (!itemId) return false
    const normalized = normalizeTaskHistory([next], state.data?.taskHistoryLimit)[0]
    if (!normalized) return false
    const list = Array.isArray(state.taskHistory) ? state.taskHistory.slice() : []
    const idx = list.findIndex((item) => String(item?.id || '').trim() === itemId)
    const prev = idx >= 0 ? list[idx] : null
    const changed = JSON.stringify(prev || null) !== JSON.stringify(normalized)
    if (idx >= 0) list[idx] = normalized
    else list.unshift(normalized)
    state.taskHistory = normalizeTaskHistory(list, state.data?.taskHistoryLimit)
    return changed
  }

  async function upsertTaskHistory(next: AiDrawTaskHistoryItem) {
    const changed = updateTaskHistoryInMemory(next)
    await saveTaskHistory().catch(() => {})
    if (changed) notify()
  }

  async function recordTaskCreationFailure(input: {
    id: string
    prompt: string
    mode: UiMode
    requestAt?: number
    providerId?: string
    providerName?: string
    model?: string
    failureReason: string
  }) {
    const itemId = String(input.id || '').trim()
    if (!itemId) return
    const snap = activeProviderSnapshot()
    await upsertTaskHistory({
      id: itemId,
      taskId: '',
      mode: input.mode,
      requestAt: Number.isFinite(Number(input.requestAt)) ? Number(input.requestAt) : Date.now(),
      updatedAt: Date.now(),
      providerId: String(input.providerId || snap.providerId || '').trim(),
      providerName: String(input.providerName || snap.providerName || '').trim(),
      model: String(input.model || snap.model || '').trim(),
      prompt: String(input.prompt || ''),
      status: 'failed',
      success: false,
      failureReason: String(input.failureReason || '创建后台任务失败'),
    })
  }

  function getTaskHistoryItemByTaskId(taskId: string) {
    const tid = String(taskId || '').trim()
    if (!tid) return null
    return state.taskHistory.find((item) => String(item?.taskId || '').trim() === tid) || null
  }

  async function recordTaskHistoryStart(input: {
    taskId: string
    prompt: string
    mode: UiMode
    requestAt?: number
    providerId?: string
    providerName?: string
    model?: string
  }) {
    const taskId = String(input.taskId || '').trim()
    if (!taskId) return
    const snap = activeProviderSnapshot()
    await upsertTaskHistory({
      id: taskId,
      taskId,
      mode: input.mode,
      requestAt: Number.isFinite(Number(input.requestAt)) ? Number(input.requestAt) : Date.now(),
      updatedAt: Date.now(),
      providerId: String(input.providerId || snap.providerId || '').trim(),
      providerName: String(input.providerName || snap.providerName || '').trim(),
      model: String(input.model || snap.model || '').trim(),
      prompt: String(input.prompt || ''),
      status: 'pending',
      success: null,
      failureReason: '',
    })
  }

  async function recordTaskHistoryStatus(task: any, patch?: { prompt?: string; failureReason?: string }) {
    const taskId = String(task?.id || '').trim()
    if (!taskId) return
    const prev = getTaskHistoryItemByTaskId(taskId)
    const snap = activeProviderSnapshot()
    const status = normalizeTaskHistoryStatus(task?.status)
    const failureReason = typeof patch?.failureReason === 'string' ? patch.failureReason : String(prev?.failureReason || '')
    await upsertTaskHistory({
      id: prev?.id || taskId,
      taskId,
      mode: prev?.mode || 'normal',
      requestAt: Number(prev?.requestAt || Date.now()),
      updatedAt: Date.now(),
      providerId: String(prev?.providerId || snap.providerId || '').trim(),
      providerName: String(prev?.providerName || snap.providerName || '').trim(),
      model: String(prev?.model || snap.model || '').trim(),
      prompt: typeof patch?.prompt === 'string' ? patch.prompt : String(prev?.prompt || ''),
      status,
      success: taskHistorySuccessFromStatus(status),
      failureReason: status === 'failed' ? failureReason : '',
    })
  }

  function updateDebugRecordFromTask(task: any, fallbackStatus?: AiDrawDebugRecord['status']) {
    const taskId = String(task?.id || '').trim()
    if (!taskId || !task?.debug) return
    const taskStatusRaw = String(task?.status || '').trim()
    const nextStatus: AiDrawDebugRecord['status'] =
      taskStatusRaw === 'pending' || taskStatusRaw === 'running' || taskStatusRaw === 'succeeded' || taskStatusRaw === 'failed' || taskStatusRaw === 'canceled' || taskStatusRaw === 'canceling'
        ? taskStatusRaw
        : fallbackStatus || 'unknown'
    state.lastDebugRecord = {
      ...task.debug,
      status: nextStatus,
    }
    notify()
  }

  async function clearTaskHistory() {
    state.taskHistory = []
    await taskHistoryStore.write([]).catch(() => {})
    notify()
  }

  function upsertTask(item: Partial<AiDrawTaskItem> & { id: string }) {
    const tid = String(item.id || '').trim()
    if (!tid) return false

    const list = Array.isArray(state.tasks) ? state.tasks : []
    const idx = list.findIndex((x) => x && x.id === tid)
    const prev = idx >= 0 ? list[idx] : null
    const status = Object.prototype.hasOwnProperty.call(item, 'status')
      ? String(item.status || '').trim() || 'pending'
      : String(prev?.status || 'pending')
    const prompt = Object.prototype.hasOwnProperty.call(item, 'prompt') ? String(item.prompt || '') : String(prev?.prompt || '')
    const at = Object.prototype.hasOwnProperty.call(item, 'at') ? Number(item.at) : Number(prev?.at || Date.now())

    const merged: AiDrawTaskItem = { id: tid, status, prompt, at: Number.isFinite(at) ? at : Date.now() }
    const changed = !prev || prev.status !== merged.status || prev.prompt !== merged.prompt || prev.at !== merged.at

    if (idx >= 0) list[idx] = merged
    else list.unshift(merged)
    state.tasks = list.slice(0, 50)
    return changed
  }

  function removeTask(taskId: string) {
    const tid = String(taskId || '').trim()
    if (!tid) return false
    const list = Array.isArray(state.tasks) ? state.tasks : []
    const next = list.filter((x) => x && x.id !== tid)
    state.tasks = next
    return next.length !== list.length
  }

  function getActiveTasks() {
    const list = Array.isArray(state.tasks) ? state.tasks : []
    return list.filter((t) => t && !isTaskDone(String(t.status || '')))
  }

  async function applyImageHistoryIndex(index: number) {
    const idx = Number(index)
    if (!Number.isFinite(idx) || idx < 0) return
    const item = state.imageHistory[idx]
    if (!item) return
    state.imageHistoryIndex = idx
    state.savedPath = String(item.savedPath || '')

    if (item.dataUrl) {
      state.imageDataUrl = item.dataUrl
      item.loading = false
      item.error = ''
      notify()
      return
    }

    state.imageDataUrl = ''
    item.loading = true
    item.error = ''
    notify()

    const loaded = await outputImages.read(state.savedPath).catch(() => '')
    if (!loaded) {
      item.loading = false
      item.error = '加载失败'
      notify()
      return
    }
    if (state.imageHistoryIndex !== idx) return
    item.dataUrl = String(loaded).trim()
    state.imageDataUrl = item.dataUrl
    item.loading = false
    item.error = ''
    notify()
  }

  async function refreshImageHistoryFromOutputDir(preferPath = '') {
    const paths = await outputImages.list().catch(() => [])
    const list = (Array.isArray(paths) ? paths : []).map((x) => String(x || '').trim()).filter(Boolean)
    const prevByPath = new Map(
      (Array.isArray(state.imageHistory) ? state.imageHistory : [])
        .map((it) => [String(it?.savedPath || '').trim(), it] as const)
        .filter(([p]) => !!p),
    )
    state.imageHistory = list.reverse().map((savedPath) => {
      const prev = prevByPath.get(savedPath)
      return prev || { savedPath, dataUrl: '', loading: false, error: '' }
    })

    deps.clearImageThumbQueue()

    if (!state.imageHistory.length) {
      state.imageHistoryIndex = -1
      state.imageDataUrl = ''
      state.savedPath = ''
      notify()
      return
    }

    let target = String(preferPath || '').trim()
    if (!target) target = String(state.savedPath || '').trim()

    let index = state.imageHistory.length - 1
    if (target) {
      const found = state.imageHistory.findIndex((it) => String(it.savedPath || '') === target)
      if (found >= 0) index = found
    }
    await applyImageHistoryIndex(index)
  }

  function ensureImageHistoryItemLoaded(savedPath: string) {
    deps.enqueueImageThumb(savedPath)
  }

  async function switchImageHistory(direction: -1 | 1) {
    if (!state.imageHistory.length) return
    const step = direction < 0 ? -1 : 1
    if (step < 0 && state.imageHistoryIndex === -1) {
      await applyImageHistoryIndex(state.imageHistory.length - 1)
      return
    }
    const next = state.imageHistoryIndex + step
    if (next < 0 || next >= state.imageHistory.length) return
    await applyImageHistoryIndex(next)
  }

  function isShrinkRefImagesEnabled() {
    return !(state.data && state.data.shrinkRefImages === false)
  }

  async function applyTaskCompletion(task: any) {
    const status = String(task?.status || '')
    const taskId = String(task?.id || '').trim()

    if (status === 'succeeded') {
      try {
        const localCtx = taskId ? localEditContextByTaskId.get(taskId) : null

        if (localCtx) {
          localEditContextByTaskId.delete(taskId)
          const patch = String(task?.imageDataUrl || '').trim()
          if (!patch) throw new Error('未拿到图片数据（请确保服务端返回 base64 图片）')

          const finalDataUrl = await compositePatchToBase(localCtx.baseDataUrl, patch, localCtx.selPx)
          if (!finalDataUrl) throw new Error('合成失败：无法把结果贴回原图')

          // 局部模式：输出图与底图分离展示。
          // - 不替换底图（state.edit.baseDataUrl）
          // - 不清空选区（state.edit.sel）
          state.imageDataUrl = finalDataUrl
          state.savedPath = ''
          notify()

          if (state.data && state.data.autoSave) {
            const savedPath = await outputImages.saveBase64(finalDataUrl).catch(() => '')
            if (savedPath) {
              state.savedPath = savedPath
              await refreshImageHistoryFromOutputDir(state.savedPath)
              host.toast('已生成并保存')
            }
            await recordTaskHistoryStatus(task)
          } else {
            host.toast('已生成（已贴回选区）')
            await recordTaskHistoryStatus(task)
          }
          return
        }

        const savedPath = String(task?.savedPath || '').trim()
        const generatedDataUrl = String(task?.imageDataUrl || '').trim()
        if (savedPath) {
          state.savedPath = savedPath
          await refreshImageHistoryFromOutputDir(state.savedPath)
          host.toast('已生成并保存')
          await recordTaskHistoryStatus(task)
          return
        }
        if (!generatedDataUrl) throw new Error('未拿到图片数据（b64_json）')

        state.imageDataUrl = generatedDataUrl
        state.savedPath = ''
        notify()
        host.toast('已生成')
        await recordTaskHistoryStatus(task)
        return
      } catch (e: any) {
        const msg = String(e?.message || e || '生成失败')
        state.error = formatAiDrawError({ hint: '生成失败', stage: '处理任务结果', rawMessage: msg })
        await recordTaskHistoryStatus({ ...task, status: 'failed' }, { failureReason: msg })
        notify()
        host.toast(`生成失败：${msg}`)
        return
      }
    }

    if (status === 'failed') {
      const taskErr = String((task as any)?.error || '').trim()
      const msg = formatAiDrawError({
        hint: '生成失败',
        stage: '后台任务执行',
        taskError: taskErr,
        rawMessage: taskErr || '请求失败',
      })
      state.error = msg
      await recordTaskHistoryStatus(task, { failureReason: String(taskErr || '请求失败') })
      notify()
      host.toast(`生成失败：${String(taskErr || '请求失败')}`)
      return
    }

    if (status === 'canceled' || status === 'canceling') {
      await recordTaskHistoryStatus(task)
    }
  }

  async function pollTasks() {
    if (taskPolling) return
    const active = getActiveTasks()
    if (!active.length) return

    taskPolling = true
    try {
      const infos = await Promise.all(active.map((t) => generation.get(String(t.id || '')).catch(() => null)))
      let changed = false
      for (const info of infos) {
        if (!info) continue
        const tid = String(info.id || '').trim()
        if (!tid) continue
        const st = String(info.status || '')
        if (upsertTask({ id: tid, status: st })) changed = true
        if (isTaskDone(st)) {
          updateDebugRecordFromTask(info)
          await applyTaskCompletion(info)
          removeTask(tid)
          changed = true
        }
      }
      if (changed) notify()
    } finally {
      taskPolling = false
    }
  }

  async function generateNormal() {
    const prompt = String(state.prompt || '').trim()
    if (!prompt) {
      state.error = '请输入提示词'
      notify()
      return
    }

    const p = activeProvider(state.data)
    if (!p) {
      state.error = '请先配置供应商'
      notify()
      return
    }
    const baseUrl = trimSlash(String(p?.baseUrl || ''))
    const apiKey = String(p?.apiKey || '').trim()
    if (!isHttpBaseUrl(baseUrl)) {
      state.error = '请先在设置里配置 Base URL（http:// 或 https://）'
      notify()
      return
    }
    if (!apiKey) {
      state.error = '请先在设置里填写 API Key'
      notify()
      return
    }
    const model = resolveModel(p)
    if (!model) {
      state.error = '请先配置模型'
      notify()
      return
    }

    const rawBatch = String(state.batchCount || '')
    const batch = normalizeBatchCount(rawBatch, MAX_BATCH_COUNT)
    if (String(batch) !== rawBatch.trim()) state.batchCount = String(batch)

    state.submitting = true
    state.error = ''
    deps.addPromptHistory(prompt)
    notify()

    try {
      const refImages = []
      const rawRefs = (Array.isArray(state.refImages) ? state.refImages : []).slice(0, MAX_REF_IMAGES)
      for (const image of rawRefs) {
        const dataUrl = String(image?.dataUrl || '').trim()
        if (!dataUrl.startsWith('data:image/')) continue
        const safeUrl = isShrinkRefImagesEnabled()
          ? await shrinkRefImageDataUrl(dataUrl, { maxDimension: REF_SHRINK_MAX_DIMENSION, ifOverBytes: REF_SHRINK_IF_OVER_BYTES }).catch(() => dataUrl)
          : dataUrl
        if (safeUrl.startsWith('data:image/')) refImages.push({ name: String(image?.name || '图片'), dataUrl: safeUrl, sourcePath: String((image as any)?.sourcePath || '') || undefined })
      }
      if (String(p?.protocol || 'images') !== 'chat' && refImages.length) host.toast('已选参考图：自动使用 /images/edits（多图参考）')

      const tasks = await generation.createNormal({
        provider: p,
        prompt,
        refImages,
        batchCount: batch,
        autoSave: !!state.data?.autoSave,
        shrinkRefImages: isShrinkRefImagesEnabled(),
        debugMode: !!state.data?.debugMode,
        requestTimeoutSec: normalizeRequestTimeoutSec(state.data?.requestTimeoutSec ?? DEFAULT_REQUEST_TIMEOUT_SEC),
      })
      const requestAt = Date.now()
      const providerSnapshot = activeProviderSnapshot()
      const ids: string[] = []
      for (const task of tasks) {
        const taskId = String(task?.id || '').trim()
        if (!taskId) continue
        ids.push(taskId)
        upsertTask({ id: taskId, status: String(task.status || 'pending'), prompt, at: task.createdAt || Date.now() })
        await recordTaskHistoryStart({
          taskId,
          prompt,
          mode: 'normal',
          requestAt,
          providerId: providerSnapshot.providerId,
          providerName: providerSnapshot.providerName,
          model: providerSnapshot.model,
        })
      }

      if (!ids.length) throw new Error('创建后台任务失败')
      if (state.data) {
        state.data.pendingTaskId = ids[ids.length - 1]
        await saveSettings().catch(() => {})
      }
      state.submitting = false
      notify()
    } catch (e: any) {
      const providerSnapshot = activeProviderSnapshot()
      await recordTaskCreationFailure({
        id: `submit-failed-${Date.now()}-${Math.random().toString(16).slice(2)}`,
        prompt,
        mode: 'normal',
        requestAt: Date.now(),
        providerId: providerSnapshot.providerId,
        providerName: providerSnapshot.providerName,
        model: providerSnapshot.model,
        failureReason: String(e?.message || e || '请求失败'),
      })
      state.submitting = false
      state.error = formatAiDrawError({
        hint: '生成失败',
        stage: '创建后台任务',
        rawMessage: String(e?.message || e || '请求失败'),
      })
      notify()
    }
  }

  async function generateLocalEdit() {
    const prompt = String(state.prompt || '').trim()
    if (!prompt) {
      state.error = '请输入提示词'
      notify()
      return
    }

    const baseUrl = String(state.edit?.baseDataUrl || '').trim()
    if (!baseUrl.startsWith('data:image/')) {
      state.error = '请先选择一张图片'
      notify()
      return
    }

    const selPx = selRectToPixels(state.edit?.sel, state.edit?.baseW, state.edit?.baseH)
    if (!selPx) {
      state.error = '请在图片上拖拽选择矩形区域'
      notify()
      return
    }

    const p = activeProvider(state.data)
    if (!p) {
      state.error = '请先配置供应商'
      notify()
      return
    }
    const base = trimSlash(String(p?.baseUrl || ''))
    const apiKey = String(p?.apiKey || '').trim()
    if (!isHttpBaseUrl(base)) {
      state.error = '请先在设置里配置 Base URL（http:// 或 https://）'
      notify()
      return
    }
    if (!apiKey) {
      state.error = '请先在设置里填写 API Key'
      notify()
      return
    }
    if (String(p?.protocol || 'images') !== 'chat') {
      state.error = '局部修改需要 chat 协议（/chat/completions）'
      notify()
      return
    }

    const model = resolveModel(p)
    if (!model) {
      state.error = '请先配置模型'
      notify()
      return
    }

    state.submitting = true
    state.error = ''
    deps.addPromptHistory(prompt)
    notify()

    try {
      const cropPng = await cropDataUrlByPixels(baseUrl, selPx)
      if (!cropPng) throw new Error('裁剪失败：无法生成选区图片')
      const cropForSend = isShrinkRefImagesEnabled()
        ? await shrinkRefImageDataUrl(cropPng, { maxDimension: REF_SHRINK_MAX_DIMENSION, ifOverBytes: REF_SHRINK_IF_OVER_BYTES }).catch(() => cropPng)
        : cropPng

      const refUrls = (Array.isArray(state.refImages) ? state.refImages : [])
        .map((x) => String(x && x.dataUrl ? x.dataUrl : '').trim())
        .filter((x) => x.startsWith('data:image/'))
        .slice(0, MAX_REF_IMAGES)

      const refForSend: Array<{ name: string; dataUrl: string; sourcePath?: string }> = []
      for (const u of refUrls) {
        const safeUrl = isShrinkRefImagesEnabled()
          ? await shrinkRefImageDataUrl(u, { maxDimension: REF_SHRINK_MAX_DIMENSION, ifOverBytes: REF_SHRINK_IF_OVER_BYTES }).catch(() => u)
          : u
        if (String(safeUrl || '').startsWith('data:image/')) refForSend.push({ name: '参考图', dataUrl: safeUrl })
      }

      const created = await generation.createLocalEdit({
        provider: p,
        prompt,
        cropImage: { name: state.edit.baseName || '选区图片', dataUrl: cropForSend, width: selPx.w, height: selPx.h },
        refImages: refForSend,
        autoSave: false,
        shrinkRefImages: isShrinkRefImagesEnabled(),
        debugMode: !!state.data?.debugMode,
        requestTimeoutSec: normalizeRequestTimeoutSec(state.data?.requestTimeoutSec ?? DEFAULT_REQUEST_TIMEOUT_SEC),
      })

      const taskId = String(created && (created as any).id ? (created as any).id : '').trim()
      if (!taskId) throw new Error('创建后台任务失败')

      localEditContextByTaskId.set(taskId, { baseDataUrl: baseUrl, selPx })
      upsertTask({ id: taskId, status: String(created.status || 'pending'), prompt, at: created.createdAt || Date.now() })
      const providerSnapshot = activeProviderSnapshot()
      await recordTaskHistoryStart({
        taskId,
        prompt,
        mode: 'local-edit',
        requestAt: Date.now(),
        providerId: providerSnapshot.providerId,
        providerName: providerSnapshot.providerName,
        model: providerSnapshot.model,
      })
      state.submitting = false
      notify()
    } catch (e: any) {
      const providerSnapshot = activeProviderSnapshot()
      await recordTaskCreationFailure({
        id: `submit-failed-${Date.now()}-${Math.random().toString(16).slice(2)}`,
        prompt,
        mode: 'local-edit',
        requestAt: Date.now(),
        providerId: providerSnapshot.providerId,
        providerName: providerSnapshot.providerName,
        model: providerSnapshot.model,
        failureReason: String(e?.message || e || '请求失败'),
      })
      state.submitting = false
      state.error = formatAiDrawError({
        hint: '生成失败',
        stage: '提交局部任务',
        rawMessage: String(e?.message || e || '请求失败'),
      })
      notify()
    }
  }

  async function pickOutputDir() {
    const picked = await outputImages.pickOutputDir().catch((e: any) => {
      host.toast(`选择目录失败：${String(e?.message || e)}`)
      return null
    })
    if (!picked) return
    state.outputDir = String(picked || '')
    host.toast('输出目录已更新')
    await refreshImageHistoryFromOutputDir()
  }

  async function openOutputDir() {
    await outputImages.openOutputDir().catch((e: any) => host.toast(`打开目录失败：${String(e?.message || e)}`))
  }

  async function exportOutputImages(paths: string[]) {
    const uniq = normalizeImagePaths(paths)
    if (!uniq.length) return

    const targetDir = await outputImages.pickExportDir().catch((e: any) => {
      host.toast(`选择导出目录失败：${String(e?.message || e)}`)
      return null
    })
    if (!targetDir) return

    const exportedPaths = await outputImages.exportToDir(uniq, targetDir).catch((e: any) => {
      host.toast(`导出失败：${String(e?.message || e)}`)
      throw e
    })
    const count = Array.isArray(exportedPaths) ? exportedPaths.length : 0
    host.toast(count > 1 ? `已导出 ${count} 张图片` : '已导出图片')
  }

  async function copyImage() {
    if (!state.imageDataUrl) return
    await clipboard.writeImage(state.imageDataUrl).then(
      () => host.toast('已复制图片到剪贴板'),
      (e: any) => host.toast(`复制失败：${String(e?.message || e)}`),
    )
  }

  async function saveImage() {
    if (!state.imageDataUrl) return
    const p = await outputImages.saveBase64(state.imageDataUrl).catch((e: any) => {
      host.toast(`保存失败：${String(e?.message || e)}`)
      return ''
    })
    if (!p) return
    state.savedPath = p
    await refreshImageHistoryFromOutputDir(state.savedPath)
    notify()
    host.toast('已保存图片')
  }

  async function deleteCurrentOutputImage() {
    const idx = Number(state.imageHistoryIndex)
    const list = Array.isArray(state.imageHistory) ? state.imageHistory : []
    const item = Number.isFinite(idx) && idx >= 0 ? list[idx] : null
    const path = String(item?.savedPath || '').trim() || String(state.savedPath || '').trim()
    if (!path) {
      host.toast('暂无可删除的已保存图片')
      return
    }

    // 删除后尽量停留在“邻近”的图片，而不是总是跳到最新。
    let preferPath = ''
    if (item && list.length) {
      const next = idx < list.length - 1 ? String(list[idx + 1]?.savedPath || '') : ''
      const prev = idx > 0 ? String(list[idx - 1]?.savedPath || '') : ''
      preferPath = next || prev
    }

    await outputImages.delete(path).catch((e: any) => {
      host.toast(`删除失败：${String(e?.message || e)}`)
      throw e
    })

    if (state.savedPath === path) state.savedPath = ''
    if (state.imageDataUrl && item) {
      state.imageDataUrl = ''
    }

    await refreshImageHistoryFromOutputDir(preferPath)
    notify()
    host.toast('已删除')
  }

  async function deleteOutputImages(paths: string[]) {
    const uniq = normalizeImagePaths(paths)
    if (!uniq.length) return

    const currentPath = String(state.savedPath || '').trim()
    const currentIndex = Number(state.imageHistoryIndex)
    const currentItem = Number.isFinite(currentIndex) && currentIndex >= 0 ? state.imageHistory[currentIndex] : null
    const currentVisiblePath = String(currentItem?.savedPath || '').trim()
    const deletingCurrent = uniq.includes(currentVisiblePath || currentPath)

    let preferPath = ''
    if (deletingCurrent && currentItem && state.imageHistory.length) {
      for (let i = currentIndex + 1; i < state.imageHistory.length; i++) {
        const p = String(state.imageHistory[i]?.savedPath || '').trim()
        if (p && !uniq.includes(p)) {
          preferPath = p
          break
        }
      }
      if (!preferPath) {
        for (let i = currentIndex - 1; i >= 0; i--) {
          const p = String(state.imageHistory[i]?.savedPath || '').trim()
          if (p && !uniq.includes(p)) {
            preferPath = p
            break
          }
        }
      }
    }

    let ok = 0
    let failed = 0
    let firstError = ''

    for (const p of uniq) {
      let success = true
      await outputImages.delete(p).catch((e: any) => {
        success = false
        failed++
        if (!firstError) firstError = String(e?.message || e || 'unknown')
      })
      if (success) ok++
    }

    if (ok && uniq.includes(currentPath)) state.savedPath = ''
    if (ok && deletingCurrent) state.imageDataUrl = ''

    const batch = uniq.length > 1
    if (ok && failed) host.toast(`已删除 ${ok} 张，失败 ${failed} 张${firstError ? `：${firstError}` : ''}`)
    else if (ok && batch) host.toast(`已删除 ${ok} 张`)
    else if (failed) host.toast(`删除失败：${firstError || '请稍后重试'}`)

    await refreshImageHistoryFromOutputDir(preferPath)
    notify()
  }

  async function cancelTask(taskId: string) {
    const tid = String(taskId || '').trim()
    if (!tid) return
    upsertTask({ id: tid, status: 'canceling' })
    await recordTaskHistoryStatus({ id: tid, status: 'canceling' })
    notify()
    await generation.cancel(tid).catch(() => {})
    void pollTasks()
  }

  async function cancelAllTasks() {
    const active = getActiveTasks()
    if (!active.length) return
    for (const t of active) {
      upsertTask({ id: t.id, status: 'canceling' })
      await recordTaskHistoryStatus({ id: t.id, status: 'canceling' }, { prompt: String(t.prompt || '') })
    }
    notify()
    await Promise.allSettled(active.map((t) => generation.cancel(t.id)))
    void pollTasks()
  }

  return {
    saveTaskHistory,
    recordTaskCreationFailure,
    recordTaskHistoryStart,
    updateDebugRecordFromTask,
    clearTaskHistory,
    upsertTask,
    removeTask,
    getActiveTasks,
    refreshImageHistoryFromOutputDir,
    ensureImageHistoryItemLoaded,
    switchImageHistory,
    applyTaskCompletion,
    pollTasks,
    generateNormal,
    generateLocalEdit,
    pickOutputDir,
    openOutputDir,
    exportOutputImages,
    copyImage,
    saveImage,
    deleteCurrentOutputImage,
    deleteOutputImages,
    cancelTask,
    cancelAllTasks,
  }
}
