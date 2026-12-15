import { describe, expect, it } from 'vitest'
import { createAiDrawController } from './createController'
import type { AiDrawGateway } from '../gateway/types'
import { defaultComfyWorkflowLibrary } from '../core/comfyui'
import { defaultPromptLibrary, defaultRefLibraryIndex, defaultSettings } from '../core/schema'

function createFakeGateway() {
  let settings = defaultSettings()
  let promptLib = defaultPromptLibrary()
  let refIndex = defaultRefLibraryIndex()
  let workflows = defaultComfyWorkflowLibrary()
  let taskHistory: any[] = []
  let outputDir = 'E:/tmp/outputs'
  let outputPaths = ['out-1.png']
  let refPaths = ['ref-1.png']
  const storageListeners = new Set<(event: { scope: string }) => void>()

  const gateway: AiDrawGateway = {
    runtime: 'ui',
    host: {
      back: async () => {},
      toast: () => {},
      startDragging: async () => {},
    },
    clipboard: {
      writeText: async () => {},
      writeImage: async () => {},
      readImage: async () => null,
    },
    settingsStore: {
      read: async () => structuredClone(settings),
      write: async (next) => {
        settings = structuredClone(next)
      },
    },
    taskHistoryStore: {
      read: async () => structuredClone(taskHistory),
      write: async (items) => {
        taskHistory = structuredClone(items)
      },
    },
    promptLibraryStore: {
      read: async () => structuredClone(promptLib),
      write: async (next) => {
        promptLib = structuredClone(next)
      },
    },
    referenceLibraryIndexStore: {
      read: async () => structuredClone(refIndex),
      write: async (next) => {
        refIndex = structuredClone(next)
      },
    },
    comfyWorkflowsStore: {
      read: async () => structuredClone(workflows),
      write: async (next) => {
        workflows = structuredClone(next)
      },
    },
    outputImages: {
      getOutputDir: async () => outputDir,
      pickOutputDir: async () => null,
      pickExportDir: async () => null,
      openOutputDir: async () => {},
      list: async () => [...outputPaths],
      read: async () => 'data:image/png;base64,iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAQAAAC1HAwCAAAAC0lEQVR42mP8/x8AAwMCAO+/p9sAAAAASUVORK5CYII=',
      saveBase64: async () => 'saved.png',
      exportToDir: async () => [],
      delete: async () => {},
    },
    referenceImages: {
      pick: async () => [],
      list: async () => [...refPaths],
      read: async () => 'data:image/png;base64,iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAQAAAC1HAwCAAAAC0lEQVR42mP8/x8AAwMCAO+/p9sAAAAASUVORK5CYII=',
      saveBase64: async () => 'saved-ref.png',
      delete: async () => {},
    },
    generation: {
      createNormal: async () => [],
      createLocalEdit: async () => {
        throw new Error('not used')
      },
      get: async () => null,
      list: async () => [],
      cancel: async () => {},
      subscribe: () => () => {},
    },
    onStorageChanged: (listener) => {
      storageListeners.add(listener)
      return () => storageListeners.delete(listener)
    },
  }

  return {
    gateway,
    mutateSettings: (fn: (s: typeof settings) => void) => fn(settings),
    mutatePromptLib: (fn: (p: typeof promptLib) => void) => fn(promptLib),
    mutateRefLib: (paths: string[], fn: (idx: typeof refIndex) => void) => {
      refPaths = paths
      fn(refIndex)
    },
    mutateWorkflows: (fn: (w: typeof workflows) => void) => fn(workflows),
    mutateOutputs: (dir: string, paths: string[]) => {
      outputDir = dir
      outputPaths = paths
    },
    mutateTaskHistory: (items: any[]) => {
      taskHistory = items
    },
    emitStorageChanged: (scope: string) => {
      for (const listener of storageListeners) listener({ scope })
    },
  }
}

async function flushAsync() {
  for (let i = 0; i < 6; i++) {
    await Promise.resolve()
  }
}

describe('控制器收到外部 storage.changed 事件时自动按域刷新', () => {
  it('按 scope 同步 settings / promptLibrary / refLibrary / comfyWorkflows / outputImages / taskHistory', async () => {
    const fake = createFakeGateway()
    const controller = createAiDrawController(fake.gateway)
    await controller.init()

    fake.mutateSettings((s) => {
      s.debugMode = true
      s.providers[0].name = 'CLI 新增供应商'
    })
    fake.emitStorageChanged('settings')
    await flushAsync()
    expect(controller.getState().data?.debugMode).toBe(true)
    expect(controller.getState().data?.providers[0].name).toBe('CLI 新增供应商')

    fake.mutatePromptLib((lib) => {
      lib.folders[0].prompts.push({ id: 'plp_ext', text: '外部写入提示词', at: Date.now() })
    })
    fake.emitStorageChanged('promptLibrary')
    await flushAsync()
    expect(controller.getState().promptLib.data?.folders[0].prompts.some((p) => p.id === 'plp_ext')).toBe(true)

    fake.mutateRefLib(['ref-1.png', 'ref-2.png'], (idx) => {
      idx.folders.push({ id: 'rlf_ext', name: '外部收藏夹', parentId: null, at: Date.now() })
      idx.folderIdsByPath['ref-2.png'] = ['rlf_ext']
    })
    fake.emitStorageChanged('refLibrary')
    await flushAsync()
    expect(controller.getState().refLibrary.paths).toContain('ref-2.png')
    expect(controller.getState().refLibrary.index?.folders.some((f) => f.id === 'rlf_ext')).toBe(true)

    fake.mutateWorkflows((wf) => {
      wf.workflows.push({
        id: 'cwf_ext',
        name: 'CLI 工作流',
        description: 'test',
        rawWorkflow: { '1': { class_type: 'KSampler', inputs: { steps: 20 } } },
        params: [],
        values: {},
        updatedAt: Date.now(),
      })
      wf.activeWorkflowId = 'cwf_ext'
    })
    fake.emitStorageChanged('comfyWorkflows')
    await flushAsync()
    expect(controller.getState().comfy.workflows.workflows.some((w) => w.id === 'cwf_ext')).toBe(true)

    fake.mutateOutputs('E:/tmp/new-outputs', ['out-2.png'])
    fake.emitStorageChanged('outputImages')
    await flushAsync()
    expect(controller.getState().outputDir).toBe('E:/tmp/new-outputs')
    expect(controller.getState().imageHistory.some((img) => img.savedPath === 'out-2.png')).toBe(true)

    fake.mutateTaskHistory([
      {
        id: 'th_ext',
        taskId: 'gen-ext-1',
        mode: 'normal',
        requestAt: Date.now(),
        updatedAt: Date.now(),
        providerId: 'prov-1',
        providerName: 'CLI 供应商',
        model: 'gpt-image-1',
        prompt: '一只橘猫',
        status: 'succeeded',
        success: true,
        failureReason: '',
      },
    ])
    fake.emitStorageChanged('taskHistory')
    await flushAsync()
    expect(controller.getState().taskHistory.some((item) => item.taskId === 'gen-ext-1')).toBe(true)

    controller.dispose()
  })
})
