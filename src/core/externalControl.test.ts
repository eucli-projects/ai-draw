import { describe, expect, it } from 'vitest'
import {
  DEFAULT_EXTERNAL_CONTROL_PORT,
  buildCliConnectHint,
  isValidExternalApiKey,
  isValidExternalPort,
  normalizeExternalControlStatus,
  validateExternalControlDraft,
} from './externalControl'

describe('外部控制设置校验与状态派生', () => {
  it('默认端口为 18768 且仅接受 1..65535 整数', () => {
    expect(DEFAULT_EXTERNAL_CONTROL_PORT).toBe(18768)
    expect(isValidExternalPort(18768)).toBe(true)
    expect(isValidExternalPort(1)).toBe(true)
    expect(isValidExternalPort(65535)).toBe(true)
    expect(isValidExternalPort(0)).toBe(false)
    expect(isValidExternalPort(-1)).toBe(false)
    expect(isValidExternalPort(65536)).toBe(false)
    expect(isValidExternalPort(18768.5)).toBe(false)
    expect(isValidExternalPort(Number.NaN)).toBe(false)
  })

  it('API Key 需满足 16..256 可见非空白 ASCII 字符', () => {
    expect(isValidExternalApiKey('aidk_test_aaaaaaaaaaaaaaaaaaaaaaaa')).toBe(true)
    expect(isValidExternalApiKey('short_key_123')).toBe(false)
    expect(isValidExternalApiKey('aidk_0123456789 abcdef')).toBe(false)
    expect(isValidExternalApiKey('aidk_中文密钥不能通过校验123456')).toBe(false)
    expect(isValidExternalApiKey('a'.repeat(257))).toBe(false)
  })

  it('关闭外部控制时允许空 Key，但端口必须合法；开启时必须同时校验端口与 Key', () => {
    expect(validateExternalControlDraft({ enabled: false, port: 18768, apiKey: '' })).toEqual({
      portInvalid: false,
      keyInvalid: false,
      canSave: true,
    })
    expect(validateExternalControlDraft({ enabled: false, port: 0, apiKey: '' })).toEqual({
      portInvalid: true,
      keyInvalid: false,
      canSave: false,
    })
    expect(validateExternalControlDraft({ enabled: true, port: 18768, apiKey: '' })).toEqual({
      portInvalid: false,
      keyInvalid: true,
      canSave: false,
    })
    expect(validateExternalControlDraft({ enabled: true, port: 18768, apiKey: 'aidk_test_aaaaaaaaaaaa' })).toEqual({
      portInvalid: false,
      keyInvalid: false,
      canSave: true,
    })
  })

  it('异常原始响应归一化为安全默认值，并生成正确的 fw-aidraw 连接提示', () => {
    const normalized = normalizeExternalControlStatus(null)
    expect(normalized).toEqual({
      enabled: false,
      running: false,
      address: '',
      port: DEFAULT_EXTERNAL_CONTROL_PORT,
      apiKey: '',
      error: '',
    })
    expect(buildCliConnectHint(18768)).toContain('fw-aidraw config set --port 18768 --key-file -')
  })
})
