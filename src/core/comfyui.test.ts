import { describe, expect, it } from 'vitest'
import {
  buildComfyPromptPayload,
  extractWorkflowNodeTypes,
  normalizeComfyWorkflowLibrary,
  parseComfyApiWorkflow,
  resolveComfyFieldSchema,
} from './comfyui'

const SAMPLE_SDXL_API = {
  '3': {
    class_type: 'KSampler',
    inputs: {
      seed: 42,
      steps: 24,
      cfg: 7.0,
      sampler_name: 'dpmpp_2m',
      scheduler: 'karras',
      denoise: 1.0,
      model: ['4', 0],
      positive: ['6', 0],
      negative: ['7', 0],
      latent_image: ['5', 0],
    },
    _meta: { title: 'KSampler' },
  },
  '4': {
    class_type: 'CheckpointLoaderSimple',
    inputs: { ckpt_name: 'sdxl_base.safetensors' },
  },
  '5': {
    class_type: 'EmptyLatentImage',
    inputs: { width: 1024, height: 1024, batch_size: 1 },
  },
  '6': {
    class_type: 'CLIPTextEncode',
    inputs: { text: 'a warm sunlit studio', clip: ['4', 1] },
    _meta: { title: '正向提示词' },
  },
  '9': {
    class_type: 'SaveImage',
    inputs: { filename_prefix: '%date:yyyy-MM-dd%/ComfyUI', images: ['8', 0] },
  },
}

describe('ComfyUI 核心工作流解析与不可变载荷构造', () => {
  it('拒绝 ComfyUI 画布格式并提示导出 API 格式', () => {
    expect(() =>
      parseComfyApiWorkflow(JSON.stringify({ nodes: [{ id: 1 }], links: [] }), 'canvas.json'),
    ).toThrow(/导出 \(API\)/)
  })

  it('解析 API 工作流时跳过节点连线元组并提取所有可配置参数', () => {
    const tpl = parseComfyApiWorkflow(SAMPLE_SDXL_API, 'sdxl_demo.json')
    expect(tpl.name).toBe('sdxl_demo')
    const keys = tpl.params.map((p) => p.key)
    expect(keys).toContain('3.steps')
    expect(keys).toContain('4.ckpt_name')
    expect(keys).toContain('6.text')
    expect(keys).toContain('9.filename_prefix')
    // Linked tuple inputs must be skipped
    expect(keys).not.toContain('3.model')
    expect(keys).not.toContain('6.clip')
    expect(keys).not.toContain('9.images')
    expect(extractWorkflowNodeTypes(tpl.rawWorkflow)).toEqual([
      'CLIPTextEncode',
      'CheckpointLoaderSimple',
      'EmptyLatentImage',
      'KSampler',
      'SaveImage',
    ])
  })

  it('结合服务端 object_info 自动推导出下拉框、数值范围与多行文本控件类型', () => {
    const tpl = parseComfyApiWorkflow(SAMPLE_SDXL_API, 'sdxl')
    const objectInfo = {
      CheckpointLoaderSimple: {
        input: { required: { ckpt_name: [['model_a.safetensors', 'model_b.safetensors']] } },
      },
      KSampler: {
        input: { required: { steps: ['INT', { default: 20, min: 1, max: 100, step: 1 }], seed: ['INT', { min: 0 }] } },
      },
      CLIPTextEncode: {
        input: { required: { text: ['STRING', { multiline: true }] } },
      },
    }

    const ckptParam = tpl.params.find((p) => p.key === '4.ckpt_name')!
    const ckptSchema = resolveComfyFieldSchema(ckptParam, tpl.values[ckptParam.key], objectInfo)
    expect(ckptSchema.kind).toBe('select')
    expect(ckptSchema.options).toEqual(['model_a.safetensors', 'model_b.safetensors'])
    expect(ckptSchema.fromLiveSchema).toBe(true)

    const stepsParam = tpl.params.find((p) => p.key === '3.steps')!
    const stepsSchema = resolveComfyFieldSchema(stepsParam, tpl.values[stepsParam.key], objectInfo)
    expect(stepsSchema.kind).toBe('integer')
    expect(stepsSchema.min).toBe(1)
    expect(stepsSchema.max).toBe(100)

    const seedParam = tpl.params.find((p) => p.key === '3.seed')!
    expect(resolveComfyFieldSchema(seedParam, tpl.values[seedParam.key], objectInfo).isSeed).toBe(true)

    const textParam = tpl.params.find((p) => p.key === '6.text')!
    expect(resolveComfyFieldSchema(textParam, tpl.values[textParam.key], objectInfo).kind).toBe('multiline')
  })

  it('构建请求载荷时深拷贝模板，绝不修改原始 rawWorkflow，并支持 -1 自动随机种子', () => {
    const tpl = parseComfyApiWorkflow(SAMPLE_SDXL_API, 'sdxl')
    const beforeSnapshot = JSON.stringify(tpl.rawWorkflow)

    const payload = buildComfyPromptPayload(
      tpl,
      {
        '3.steps': '32',
        '3.cfg': '5.5',
        '3.seed': -1,
        '6.text': 'cyberpunk rooftop rain',
      },
      null,
      () => 998877,
    )

    expect(payload['3'].inputs.steps).toBe(32)
    expect(payload['3'].inputs.cfg).toBe(5.5)
    expect(payload['3'].inputs.seed).toBe(998877)
    expect(payload['6'].inputs.text).toBe('cyberpunk rooftop rain')
    // Original template untouched!
    expect(JSON.stringify(tpl.rawWorkflow)).toBe(beforeSnapshot)
  })

  it('工作流库归一化幂等', () => {
    const tpl = parseComfyApiWorkflow(SAMPLE_SDXL_API, 'sdxl')
    const lib = normalizeComfyWorkflowLibrary({ version: 1, activeWorkflowId: tpl.id, workflows: [tpl] })
    expect(lib.workflows).toHaveLength(1)
    expect(lib.activeWorkflowId).toBe(tpl.id)
    expect(normalizeComfyWorkflowLibrary(lib)).toEqual(lib)
  })
})
