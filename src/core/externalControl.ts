export const DEFAULT_EXTERNAL_CONTROL_PORT = 18768
export const MIN_EXTERNAL_CONTROL_PORT = 1
export const MAX_EXTERNAL_CONTROL_PORT = 65535
export const MIN_EXTERNAL_API_KEY_LENGTH = 16
export const MAX_EXTERNAL_API_KEY_LENGTH = 256

export type ExternalControlDraft = {
  enabled: boolean
  port: number
  apiKey: string
}

export type ExternalControlStatus = {
  enabled: boolean
  running: boolean
  address: string
  port: number
  apiKey: string
  error: string
}

export type ExternalControlValidation = {
  portInvalid: boolean
  keyInvalid: boolean
  canSave: boolean
}

export function isValidExternalPort(port: number): boolean {
  return Number.isInteger(port) && port >= MIN_EXTERNAL_CONTROL_PORT && port <= MAX_EXTERNAL_CONTROL_PORT
}

export function isValidExternalApiKey(apiKey: string): boolean {
  const trimmed = String(apiKey || '').trim()
  if (trimmed.length < MIN_EXTERNAL_API_KEY_LENGTH || trimmed.length > MAX_EXTERNAL_API_KEY_LENGTH) {
    return false
  }
  return /^[!-~]+$/.test(trimmed)
}

export function validateExternalControlDraft(draft: ExternalControlDraft): ExternalControlValidation {
  const portInvalid = !isValidExternalPort(draft.port)
  const trimmedKey = String(draft.apiKey || '').trim()
  const keyInvalid = (draft.enabled || trimmedKey !== '') && !isValidExternalApiKey(trimmedKey)
  return {
    portInvalid,
    keyInvalid,
    canSave: !portInvalid && !keyInvalid,
  }
}

export function normalizeExternalControlStatus(raw: unknown): ExternalControlStatus {
  const obj = raw && typeof raw === 'object' ? (raw as Record<string, unknown>) : {}
  const rawPort = Number(obj.port)
  const port = isValidExternalPort(rawPort) ? rawPort : DEFAULT_EXTERNAL_CONTROL_PORT
  return {
    enabled: Boolean(obj.enabled),
    running: Boolean(obj.running),
    address: String(obj.address || '').trim(),
    port,
    apiKey: String(obj.apiKey || '').trim(),
    error: String(obj.error || '').trim(),
  }
}

export function buildCliConnectHint(port: number): string {
  const safePort = isValidExternalPort(port) ? port : DEFAULT_EXTERNAL_CONTROL_PORT
  return `Get-Clipboard -Raw | fw-aidraw config set --port ${safePort} --key-file -`
}
