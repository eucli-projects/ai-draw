import * as React from 'react'
import MoreHorizRoundedIcon from '@mui/icons-material/MoreHorizRounded'
import VisibilityOffRoundedIcon from '@mui/icons-material/VisibilityOffRounded'
import VisibilityRoundedIcon from '@mui/icons-material/VisibilityRounded'
import WifiTetheringRoundedIcon from '@mui/icons-material/WifiTetheringRounded'
import {
  Box,
  Button,
  ButtonBase,
  Chip,
  IconButton,
  InputAdornment,
  Menu,
  MenuItem,
  Paper,
  Stack,
  TextField,
  Typography,
} from '@mui/material'
import type { AiDrawComfyProvider } from '../../core/schema'
import type { ComfyPingResult } from '../../core/comfyui'
import { OverlayScrollArea } from './OverlayScrollArea'
import { SortHandleButton, SortModeButton } from './SortControls'
import { SortableItem, SortableRoot, SortableSection, resolveSortMovePosition, type SortMovePosition } from './SortableDnd'

export type ComfyProviderDraft = {
  name: string
  baseUrl: string
  apiKey: string
}

export type ComfyPingState = {
  checking: boolean
  result: ComfyPingResult | null
  error: string
}

type ComfyProviderSettingsPanelProps = {
  providers: AiDrawComfyProvider[]
  activeProviderId: string
  draft: ComfyProviderDraft | null
  sortMode: boolean
  pingByProviderId: Record<string, ComfyPingState>
  onSortModeChange: (enabled: boolean) => void
  onSelectProvider: (providerId: string) => void
  onMoveProvider: (providerId: string, targetProviderId: string, position: SortMovePosition) => void
  onAddProvider: () => void
  onDuplicateProvider: (provider: AiDrawComfyProvider) => void
  onDeleteProvider: (provider: AiDrawComfyProvider) => void
  onTestProvider: (provider: AiDrawComfyProvider) => void
  deleteDisabled?: boolean
  onDraftChange: (next: ComfyProviderDraft) => void
}

const ENDPOINT_PRESETS: Array<{ label: string; name: string; baseUrl: string }> = [
  { label: '云端 Colab (18188)', name: '云端 ComfyUI (18188)', baseUrl: 'http://127.0.0.1:18188' },
  { label: '本地 Image (8188)', name: '本地 ComfyUI (8188)', baseUrl: 'http://127.0.0.1:8188' },
  { label: '本地 H3 (9188)', name: '本地 ComfyUI-H3 (9188)', baseUrl: 'http://127.0.0.1:9188' },
]

export function createComfyProviderDraft(provider: AiDrawComfyProvider | null): ComfyProviderDraft | null {
  if (!provider) return null
  return {
    name: String(provider.name || ''),
    baseUrl: String(provider.baseUrl || ''),
    apiKey: String(provider.apiKey || ''),
  }
}

function formatEndpointHost(rawUrl: string): string {
  try {
    const u = new URL(rawUrl)
    return u.host
  } catch {
    return rawUrl || '未填写地址'
  }
}

function formatPingSummary(ping?: ComfyPingState): { label: string; color: 'default' | 'success' | 'error' } | null {
  if (!ping) return null
  if (ping.checking) return { label: '检测连通中…', color: 'default' }
  if (ping.result?.ok) {
    const dev = ping.result.deviceName ? ` · ${ping.result.deviceName}` : ''
    return { label: `已在线 · ${ping.result.latencyMs}ms${dev}`, color: 'success' }
  }
  if (ping.error) return { label: ping.error, color: 'error' }
  return null
}

export function ComfyProviderSettingsPanel(props: ComfyProviderSettingsPanelProps) {
  const {
    providers,
    activeProviderId,
    draft,
    sortMode,
    pingByProviderId,
    onSortModeChange,
    onSelectProvider,
    onMoveProvider,
    onAddProvider,
    onDuplicateProvider,
    onDeleteProvider,
    onTestProvider,
    deleteDisabled = false,
    onDraftChange,
  } = props

  const providerIds = React.useMemo(
    () => providers.map((provider) => String(provider.id || '').trim()).filter(Boolean),
    [providers],
  )

  const [providerMenu, setProviderMenu] = React.useState<{ anchorEl: HTMLElement | null; providerId: string }>({
    anchorEl: null,
    providerId: '',
  })
  const [apiKeyVisible, setApiKeyVisible] = React.useState(false)

  const menuProvider = React.useMemo(
    () => providers.find((provider) => String(provider.id || '') === providerMenu.providerId) || null,
    [providerMenu.providerId, providers],
  )

  const handleProviderMove = React.useCallback(
    (activeId: string, overId: string) => {
      const position = resolveSortMovePosition(providerIds, activeId, overId)
      if (!position) return
      onMoveProvider(activeId, overId, position)
    },
    [onMoveProvider, providerIds],
  )

  const updateDraft = React.useCallback(
    (patch: Partial<ComfyProviderDraft>) => {
      if (!draft) return
      onDraftChange({ ...draft, ...patch })
    },
    [draft, onDraftChange],
  )

  const closeProviderMenu = React.useCallback(() => {
    setProviderMenu({ anchorEl: null, providerId: '' })
  }, [])

  const activePing = activeProviderId ? pingByProviderId[activeProviderId] : undefined
  const activePingBadge = formatPingSummary(activePing)

  return (
    <Box sx={{ display: 'flex', gap: 2, minHeight: 0, height: '100%' }}>
      <Paper
        variant="outlined"
        sx={{ width: 272, minWidth: 272, p: 1, display: 'flex', flexDirection: 'column', gap: 1, minHeight: 0, overflow: 'hidden' }}
      >
        <Stack direction="row" spacing={1} alignItems="center">
          <Typography sx={{ fontSize: 12, color: 'text.secondary', flex: 1 }}>ComfyUI 供应商</Typography>
        </Stack>

        <Stack direction="row" spacing={1}>
          <Button size="small" variant="outlined" onClick={onAddProvider} sx={{ flex: 1 }}>
            新增
          </Button>
          <SortModeButton enabled={sortMode} onClick={() => onSortModeChange(!sortMode)} disabled={providerIds.length <= 1} />
        </Stack>

        <OverlayScrollArea sx={{ flex: 1, minHeight: 0 }} contentSx={{ pr: 1.5, pb: 0.5, boxSizing: 'border-box' }}>
          <SortableRoot onMove={handleProviderMove}>
            <SortableSection items={providerIds}>
              <Stack spacing={0.5} sx={{ pr: 0.5 }}>
                {providers.map((provider) => {
                  const providerId = String(provider.id || '')
                  const active = providerId === activeProviderId
                  const pingOk = pingByProviderId[providerId]?.result?.ok
                  return (
                    <SortableItem key={providerId} id={providerId} disabled={!sortMode}>
                      {({ setNodeRef, setHandleRef, handleProps, isDragging, style }) => (
                        <Paper
                          ref={setNodeRef}
                          variant={active ? 'elevation' : 'outlined'}
                          elevation={active ? 1 : 0}
                          sx={{
                            width: '100%',
                            minHeight: 56,
                            opacity: isDragging ? 0.5 : 1,
                            bgcolor: active ? 'action.selected' : 'background.paper',
                            borderColor: active ? 'primary.main' : 'divider',
                            overflow: 'hidden',
                          }}
                          style={style}
                        >
                          <Stack direction="row" spacing={0.5} alignItems="stretch">
                            <ButtonBase
                              onClick={() => onSelectProvider(providerId)}
                              sx={{
                                flex: 1,
                                minWidth: 0,
                                display: 'flex',
                                alignItems: 'flex-start',
                                justifyContent: 'flex-start',
                                textAlign: 'left',
                                px: 0.75,
                                py: 0.75,
                              }}
                            >
                              <SortHandleButton
                                enabled={sortMode}
                                label={`拖拽排序 ${String(provider.name || 'ComfyUI 供应商')}`}
                                handleRef={setHandleRef}
                                handleProps={handleProps}
                                isDragging={isDragging}
                                sx={{ mr: 0.5, mt: 0.125 }}
                              />
                              <Box sx={{ minWidth: 0, flex: 1, textAlign: 'left' }}>
                                <Typography noWrap sx={{ fontSize: 13, fontWeight: active ? 700 : 600 }}>
                                  {provider.name || 'ComfyUI 供应商'}
                                </Typography>
                                <Typography noWrap sx={{ fontSize: 11, color: pingOk ? 'success.main' : 'text.secondary' }}>
                                  {formatEndpointHost(provider.baseUrl)}
                                  {pingOk ? ' · 在线' : ''}
                                </Typography>
                              </Box>
                            </ButtonBase>

                            <Box sx={{ display: 'flex', alignItems: 'center', pr: 0.25 }}>
                              <IconButton
                                size="small"
                                aria-label={`打开 ${String(provider.name || 'ComfyUI 供应商')} 操作菜单`}
                                onClick={(event) => {
                                  event.preventDefault()
                                  event.stopPropagation()
                                  setProviderMenu({ anchorEl: event.currentTarget, providerId })
                                }}
                              >
                                <MoreHorizRoundedIcon fontSize="small" />
                              </IconButton>
                            </Box>
                          </Stack>
                        </Paper>
                      )}
                    </SortableItem>
                  )
                })}
              </Stack>
            </SortableSection>
          </SortableRoot>
        </OverlayScrollArea>

        <Menu anchorEl={providerMenu.anchorEl} open={!!providerMenu.anchorEl} onClose={closeProviderMenu}>
          <MenuItem
            disabled={!menuProvider}
            onClick={() => {
              if (!menuProvider) return
              closeProviderMenu()
              onDuplicateProvider(menuProvider)
            }}
          >
            复制
          </MenuItem>
          <MenuItem
            disabled={!menuProvider || deleteDisabled}
            onClick={() => {
              if (!menuProvider || deleteDisabled) return
              closeProviderMenu()
              onDeleteProvider(menuProvider)
            }}
          >
            删除
          </MenuItem>
        </Menu>
      </Paper>

      <Paper variant="outlined" sx={{ flex: 1, minWidth: 0, display: 'flex', flexDirection: 'column', minHeight: 0, overflow: 'hidden' }}>
        <OverlayScrollArea sx={{ flex: 1, minHeight: 0 }} contentSx={{ p: 1.5, pr: 2.5, pb: 1, boxSizing: 'border-box' }}>
          {!draft ? (
            <Typography sx={{ fontSize: 13, color: 'text.secondary' }}>请选择一个 ComfyUI 供应商。</Typography>
          ) : (
            <Stack spacing={2}>
              <TextField
                fullWidth
                size="small"
                label="名称"
                value={draft.name}
                onChange={(event) => updateDraft({ name: event.target.value })}
                placeholder="例如：云端 Colab (18188)"
              />

              <TextField
                fullWidth
                size="small"
                label="ComfyUI 服务地址 (URL)"
                value={draft.baseUrl}
                onChange={(event) => updateDraft({ baseUrl: event.target.value })}
                placeholder="http://127.0.0.1:18188"
                helperText="支持本机 ComfyUI、Compute Pilot 云端中转端口或远程 ComfyUI 地址"
              />

              <Stack direction="row" spacing={0.75} flexWrap="wrap" useFlexGap alignItems="center">
                <Typography sx={{ fontSize: 11.5, color: 'text.secondary' }}>常用端口快填：</Typography>
                {ENDPOINT_PRESETS.map((preset) => (
                  <Chip
                    key={preset.baseUrl}
                    size="small"
                    label={preset.label}
                    onClick={() => updateDraft({ name: preset.name, baseUrl: preset.baseUrl })}
                    sx={{ cursor: 'pointer', fontSize: 11.5 }}
                  />
                ))}
              </Stack>

              <TextField
                fullWidth
                size="small"
                label="API Key / 认证令牌（可选）"
                value={draft.apiKey}
                onChange={(event) => updateDraft({ apiKey: event.target.value })}
                type={apiKeyVisible ? 'text' : 'password'}
                helperText="连接本机或免鉴权中转端口可留空；连接带认证网关时会自动附带请求头"
                InputProps={{
                  endAdornment: (
                    <InputAdornment position="end">
                      <IconButton
                        edge="end"
                        size="small"
                        aria-label={apiKeyVisible ? '隐藏 API Key' : '显示 API Key'}
                        onClick={() => setApiKeyVisible((visible) => !visible)}
                        onMouseDown={(event) => event.preventDefault()}
                      >
                        {apiKeyVisible ? <VisibilityOffRoundedIcon fontSize="small" /> : <VisibilityRoundedIcon fontSize="small" />}
                      </IconButton>
                    </InputAdornment>
                  ),
                }}
              />

              <Stack direction="row" spacing={1.25} alignItems="center" flexWrap="wrap" useFlexGap>
                <Button
                  size="small"
                  variant="outlined"
                  startIcon={<WifiTetheringRoundedIcon fontSize="small" />}
                  disabled={!!activePing?.checking}
                  onClick={() =>
                    onTestProvider({
                      id: activeProviderId,
                      name: draft.name,
                      baseUrl: draft.baseUrl,
                      apiKey: draft.apiKey,
                    })
                  }
                >
                  {activePing?.checking ? '测试中…' : '测试连通性'}
                </Button>
                {activePingBadge ? (
                  <Chip
                    size="small"
                    label={activePingBadge.label}
                    sx={{
                      maxWidth: 340,
                      fontWeight: 600,
                      bgcolor:
                        activePingBadge.color === 'success'
                          ? 'rgba(46, 125, 50, 0.12)'
                          : activePingBadge.color === 'error'
                            ? 'rgba(211, 47, 47, 0.12)'
                            : '#f0eee6',
                      color:
                        activePingBadge.color === 'success'
                          ? '#1e6b34'
                          : activePingBadge.color === 'error'
                            ? '#b71c1c'
                            : 'text.secondary',
                    }}
                  />
                ) : null}
              </Stack>
            </Stack>
          )}
        </OverlayScrollArea>
      </Paper>
    </Box>
  )
}
