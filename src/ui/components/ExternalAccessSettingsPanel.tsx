import * as React from 'react'
import {
  Alert,
  Box,
  Button,
  Chip,
  FormControlLabel,
  InputAdornment,
  Paper,
  Stack,
  Switch,
  TextField,
  Typography,
} from '@mui/material'
import {
  buildCliConnectHint,
  validateExternalControlDraft,
  type ExternalControlDraft,
  type ExternalControlStatus,
} from '../../core/externalControl'
import type { AiDrawGateway } from '../../gateway/types'

type ExternalAccessSettingsPanelProps = {
  gateway: AiDrawGateway
}

type LoadState =
  | { kind: 'loading' }
  | { kind: 'ready'; status: ExternalControlStatus }
  | { kind: 'error'; message: string }

function errorText(error: unknown, fallback: string): string {
  return String((error as { message?: string })?.message || error || fallback)
}

export function ExternalAccessSettingsPanel({ gateway }: ExternalAccessSettingsPanelProps) {
  const api = gateway.externalControl
  const [attempt, retry] = React.useReducer((n: number) => n + 1, 0)

  const store = React.useMemo(() => {
    let snapshot: LoadState = { kind: 'loading' }
    return {
      snapshot: () => snapshot,
      subscribe(notify: () => void) {
        if (!api) {
          snapshot = { kind: 'error', message: '当前运行环境暂不支持外部控制服务' }
          notify()
          return () => {}
        }
        let live = true
        void api
          .status()
          .then((status) => {
            if (!live) return
            snapshot = { kind: 'ready', status }
            notify()
          })
          .catch((error) => {
            if (!live) return
            snapshot = { kind: 'error', message: errorText(error, '读取外部控制状态失败') }
            notify()
          })
        return () => {
          live = false
        }
      },
    }
  }, [api, attempt])

  const loadState = React.useSyncExternalStore(store.subscribe, store.snapshot)

  if (loadState.kind === 'loading') {
    return (
      <Typography variant="body2" color="text.secondary">
        正在读取外部控制配置…
      </Typography>
    )
  }

  if (loadState.kind === 'error' || !api) {
    return (
      <Stack spacing={1.5}>
        <Alert severity="error">{loadState.kind === 'error' ? loadState.message : '当前运行环境不支持外部控制'}</Alert>
        <Box>
          <Button variant="outlined" size="small" onClick={retry}>
            重试读取
          </Button>
        </Box>
      </Stack>
    )
  }

  return <ExternalAccessForm gateway={gateway} initial={loadState.status} />
}

function ExternalAccessForm(props: { gateway: AiDrawGateway; initial: ExternalControlStatus }) {
  const { gateway, initial } = props
  const api = gateway.externalControl!
  const [status, setStatus] = React.useState<ExternalControlStatus>(initial)
  const [draft, setDraft] = React.useState<ExternalControlDraft>({
    enabled: initial.enabled,
    port: initial.port,
    apiKey: initial.apiKey,
  })
  const [showKey, setShowKey] = React.useState(false)
  const [pending, setPending] = React.useState(false)
  const [errorMsg, setErrorMsg] = React.useState('')
  const [noticeMsg, setNoticeMsg] = React.useState('')

  const validation = validateExternalControlDraft(draft)

  const runAction = async (task: () => Promise<void>) => {
    setErrorMsg('')
    setNoticeMsg('')
    setPending(true)
    try {
      await task()
    } catch (error) {
      setErrorMsg(errorText(error, '外部控制操作失败'))
    } finally {
      setPending(false)
    }
  }

  const handleSave = () =>
    void runAction(async () => {
      const next = await api.save({
        enabled: draft.enabled,
        port: draft.port,
        apiKey: draft.apiKey.trim(),
      })
      setStatus(next)
      setDraft({ enabled: next.enabled, port: next.port, apiKey: next.apiKey })
      setShowKey(false)
      const msg = next.running
        ? `外部控制已开启：http://${next.address || `127.0.0.1:${next.port}`}`
        : '外部控制设置已保存'
      setNoticeMsg(msg)
      gateway.host.toast(msg)
    })

  const handleGenerateKey = () =>
    void runAction(async () => {
      const nextKey = await api.generateKey()
      setDraft((prev) => ({ ...prev, apiKey: nextKey }))
      setShowKey(true)
      setNoticeMsg('已生成新访问 Key，请点击「保存外部控制设置」后生效')
    })

  const handleCopyKey = () =>
    void runAction(async () => {
      await gateway.clipboard.writeText(draft.apiKey)
      setNoticeMsg('已复制访问 Key')
      gateway.host.toast('已复制访问 Key')
    })

  const handleCopyCliHint = () =>
    void runAction(async () => {
      await gateway.clipboard.writeText(buildCliConnectHint(draft.port))
      setNoticeMsg('已复制 CLI 连接命令')
      gateway.host.toast('已复制 CLI 连接命令')
    })

  const badgeColor: 'error' | 'success' | 'default' = status.error ? 'error' : status.running ? 'success' : 'default'
  const badgeLabel = status.error
    ? `启动失败 · ${status.error}`
    : status.running
      ? `运行中 · http://${status.address || `127.0.0.1:${status.port}`}`
      : '未启用'

  return (
    <Paper variant="outlined" sx={{ p: 2, borderRadius: 3 }}>
      <Stack spacing={2}>
        <Stack direction="row" alignItems="center" spacing={1} flexWrap="wrap" useFlexGap>
          <Typography fontWeight={700}>外部控制访问（fw-aidraw CLI）</Typography>
          <Chip size="small" color={badgeColor} label={badgeLabel} />
        </Stack>

        <Typography variant="body2" color="text.secondary">
          仅绑定本机 127.0.0.1，需携带访问 Key 才可调用。开启后可通过独立命令行工具 fw-aidraw 管理供应商、工作流、提示词库、参考图库、出图目录并发起生图，应用界面将自动同步变更。
        </Typography>

        <Stack direction={{ xs: 'column', sm: 'row' }} spacing={2} alignItems={{ sm: 'center' }}>
          <FormControlLabel
            control={
              <Switch
                checked={draft.enabled}
                disabled={pending}
                onChange={(e) => setDraft((prev) => ({ ...prev, enabled: e.target.checked }))}
              />
            }
            label="启用外部控制"
          />
          <TextField
            label="监听端口"
            size="small"
            type="number"
            disabled={pending}
            value={draft.port || ''}
            error={validation.portInvalid}
            helperText={validation.portInvalid ? '请输入 1–65535 的整数' : '默认 18768'}
            onChange={(e) => setDraft((prev) => ({ ...prev, port: Number(e.target.value) }))}
            sx={{ width: 200 }}
          />
        </Stack>

        <TextField
          label="访问 Key"
          size="small"
          type={showKey ? 'text' : 'password'}
          value={draft.apiKey}
          autoComplete="off"
          disabled={pending}
          error={validation.keyInvalid}
          helperText={validation.keyInvalid ? '需为 16–256 位非空白可见 ASCII 字符，可点击「生成 Key」' : '仅保存在当前数据目录，请勿泄露'}
          onChange={(e) => setDraft((prev) => ({ ...prev, apiKey: e.target.value }))}
          InputProps={{
            endAdornment: (
              <InputAdornment position="end">
                <Button size="small" onClick={() => setShowKey((v) => !v)}>
                  {showKey ? '隐藏' : '显示'}
                </Button>
                <Button size="small" disabled={pending || !draft.apiKey} onClick={handleCopyKey}>
                  复制
                </Button>
              </InputAdornment>
            ),
          }}
        />

        <Stack direction="row" spacing={1} flexWrap="wrap" useFlexGap>
          <Button variant="contained" disabled={pending || !validation.canSave} onClick={handleSave}>
            保存外部控制设置
          </Button>
          <Button variant="outlined" disabled={pending} onClick={handleGenerateKey}>
            生成 Key
          </Button>
          <Button variant="text" disabled={pending} onClick={handleCopyCliHint}>
            复制 CLI 配置命令
          </Button>
        </Stack>

        {errorMsg ? <Alert severity="error">{errorMsg}</Alert> : null}
        {noticeMsg ? <Alert severity="success">{noticeMsg}</Alert> : null}

        <Paper variant="outlined" sx={{ p: 1.5, borderRadius: 2, bgcolor: 'action.hover' }}>
          <Typography variant="caption" color="text.secondary" display="block" gutterBottom>
            复制 Key 后在 PowerShell 中写入 fw-aidraw 便携配置：
          </Typography>
          <Typography variant="caption" component="pre" sx={{ m: 0, fontFamily: 'monospace', whiteSpace: 'pre-wrap' }}>
            {buildCliConnectHint(draft.port)}
            {'\n'}fw-aidraw health
          </Typography>
        </Paper>
      </Stack>
    </Paper>
  )
}
