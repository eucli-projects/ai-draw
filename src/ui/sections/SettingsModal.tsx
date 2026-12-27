import * as React from 'react'
import {
  Box,
  Button,
  Dialog,
  DialogActions,
  DialogContent,
  DialogTitle,
  FormControlLabel,
  Stack,
  Switch,
  Tab,
  Tabs,
  TextField,
  Typography,
} from '@mui/material'
import FolderOpenRoundedIcon from '@mui/icons-material/FolderOpenRounded'
import type { AiDrawGateway } from '../../gateway/types'
import type { AiDrawController, AiDrawControllerState } from '../../controller/createController'
import {
  DEFAULT_REQUEST_TIMEOUT_SEC,
  MIN_REQUEST_TIMEOUT_SEC,
  type AiDrawComfyProvider,
  type AiDrawProvider,
} from '../../core/schema'
import { OverlayScrollArea } from '../components/OverlayScrollArea'
import { ProviderSettingsPanel, type ProviderDraft } from '../components/ProviderSettingsPanel'
import { ComfyProviderSettingsPanel, type ComfyProviderDraft } from '../components/ComfyProviderSettingsPanel'
import { ExternalAccessSettingsPanel } from '../components/ExternalAccessSettingsPanel'
import type { SettingsTab } from './AppHelpers'

export type ProviderDeleteConfirmState = { open: boolean; providerId: string; name: string }

export type SettingsModalProps = {
  gateway: AiDrawGateway
  controller: AiDrawController
  state: AiDrawControllerState
  open: boolean
  onClose: () => void
  settingsTab: SettingsTab
  onSettingsTabChange: (tab: SettingsTab) => void
  provider: AiDrawProvider | null
  providers: AiDrawProvider[]
  providerDraft: ProviderDraft | null
  onProviderDraftChange: React.Dispatch<React.SetStateAction<ProviderDraft | null>>
  providerSortMode: boolean
  onProviderSortModeChange: React.Dispatch<React.SetStateAction<boolean>>
  onMoveProvider: (activeId: string, overId: string, position: 'before' | 'after') => void
  providerDeleteConfirm: ProviderDeleteConfirmState
  onProviderDeleteConfirmChange: React.Dispatch<React.SetStateAction<ProviderDeleteConfirmState>>
  comfyProvider: AiDrawComfyProvider | null
  comfyProviders: AiDrawComfyProvider[]
  comfyProviderDraft: ComfyProviderDraft | null
  onComfyDraftChange: (draft: ComfyProviderDraft) => void
  onResetComfyDraftOverride: () => void
  comfyProviderSortMode: boolean
  onComfyProviderSortModeChange: React.Dispatch<React.SetStateAction<boolean>>
  onMoveComfyProvider: (activeId: string, overId: string, position: 'before' | 'after') => void
  comfyProviderDeleteConfirm: ProviderDeleteConfirmState
  onComfyProviderDeleteConfirmChange: React.Dispatch<React.SetStateAction<ProviderDeleteConfirmState>>
  drawSettingsDraft: any
  onDrawSettingsDraftChange: React.Dispatch<React.SetStateAction<any>>
}

export function SettingsModal(props: SettingsModalProps) {
  const {
    gateway,
    controller,
    state,
    open,
    onClose,
    settingsTab,
    onSettingsTabChange,
    provider,
    providers,
    providerDraft,
    onProviderDraftChange,
    providerSortMode,
    onProviderSortModeChange,
    onMoveProvider,
    providerDeleteConfirm,
    onProviderDeleteConfirmChange,
    comfyProvider,
    comfyProviders,
    comfyProviderDraft,
    onComfyDraftChange,
    onResetComfyDraftOverride,
    comfyProviderSortMode,
    onComfyProviderSortModeChange,
    onMoveComfyProvider,
    comfyProviderDeleteConfirm,
    onComfyProviderDeleteConfirmChange,
    drawSettingsDraft,
    onDrawSettingsDraftChange,
  } = props
  const { host } = gateway
  const data = state.data

  return (
    <>
      <Dialog
        open={providerDeleteConfirm.open}
        onClose={() => onProviderDeleteConfirmChange({ open: false, providerId: '', name: '' })}
        fullWidth
        maxWidth="xs"
      >
        <DialogTitle>确认删除供应商？</DialogTitle>
        <DialogContent>
          <Typography sx={{ fontSize: 13, color: 'text.secondary' }}>将删除该供应商配置，此操作不可撤销。</Typography>
          <Typography sx={{ mt: 1, fontSize: 12 }}>{providerDeleteConfirm.name || '供应商'}</Typography>
        </DialogContent>
        <DialogActions>
          <Button onClick={() => onProviderDeleteConfirmChange({ open: false, providerId: '', name: '' })}>取消</Button>
          <Button
            color="error"
            variant="contained"
            onClick={() => {
              const pid = providerDeleteConfirm.providerId
              onProviderDeleteConfirmChange({ open: false, providerId: '', name: '' })
              if (!pid) return
              void controller.deleteProvider(pid)
            }}
          >
            删除
          </Button>
        </DialogActions>
      </Dialog>

      <Dialog
        open={comfyProviderDeleteConfirm.open}
        onClose={() => onComfyProviderDeleteConfirmChange({ open: false, providerId: '', name: '' })}
        fullWidth
        maxWidth="xs"
      >
        <DialogTitle>确认删除 ComfyUI 供应商？</DialogTitle>
        <DialogContent>
          <Typography sx={{ fontSize: 13, color: 'text.secondary' }}>将删除该 ComfyUI 节点配置，此操作不可撤销。</Typography>
          <Typography sx={{ mt: 1, fontSize: 12 }}>{comfyProviderDeleteConfirm.name || 'ComfyUI 节点'}</Typography>
        </DialogContent>
        <DialogActions>
          <Button onClick={() => onComfyProviderDeleteConfirmChange({ open: false, providerId: '', name: '' })}>取消</Button>
          <Button
            color="error"
            variant="contained"
            onClick={() => {
              const pid = comfyProviderDeleteConfirm.providerId
              onComfyProviderDeleteConfirmChange({ open: false, providerId: '', name: '' })
              if (!pid) return
              onResetComfyDraftOverride()
              void controller.deleteComfyProvider(pid)
            }}
          >
            删除
          </Button>
        </DialogActions>
      </Dialog>

      <Dialog
        open={open}
        onClose={() => {
          onResetComfyDraftOverride()
          onClose()
        }}
        maxWidth={false}
        PaperProps={{
          sx: {
            width: 860,
            maxWidth: 'calc(100vw - 24px)',
            height: 660,
            maxHeight: 'calc(100vh - 24px)',
            borderRadius: 3,
            display: 'flex',
            flexDirection: 'column',
          },
        }}
      >
        <DialogTitle sx={{ flex: '0 0 auto' }}>设置</DialogTitle>
        <DialogContent sx={{ flex: 1, minHeight: 0, overflow: 'hidden', display: 'flex', flexDirection: 'column' }}>
          <Tabs
            value={settingsTab}
            onChange={(_e, v) => {
              onResetComfyDraftOverride()
              onSettingsTabChange(v)
            }}
            sx={{ mb: 2, flex: '0 0 auto' }}
          >
            <Tab value="provider" label="供应商" />
            <Tab value="comfyui" label="ComfyUI 供应商" sx={{ textTransform: 'none' }} />
            <Tab value="draw" label="绘图" />
            <Tab value="external" label="外部控制" />
          </Tabs>

          {settingsTab === 'provider' ? (
            <Box sx={{ flex: 1, minHeight: 0 }}>
              <ProviderSettingsPanel
                providers={providers}
                activeProviderId={String(data?.activeProviderId || '')}
                draft={providerDraft}
                sortMode={providerSortMode}
                onSortModeChange={onProviderSortModeChange}
                onSelectProvider={(providerId) => void controller.setActiveProviderId(providerId)}
                onMoveProvider={onMoveProvider}
                onAddProvider={() => void controller.addProvider()}
                onDuplicateProvider={(targetProvider) =>
                  void controller.duplicateProvider(
                    String(targetProvider?.id || ''),
                    provider && targetProvider?.id === provider.id ? (providerDraft || {}) : undefined,
                  )
                }
                onDeleteProvider={(targetProvider) =>
                  onProviderDeleteConfirmChange({
                    open: true,
                    providerId: String(targetProvider?.id || ''),
                    name: String(targetProvider?.name || ''),
                  })
                }
                deleteDisabled={!provider || providers.length <= 1}
                onDraftChange={onProviderDraftChange}
              />
            </Box>
          ) : null}

          {settingsTab === 'comfyui' ? (
            <Box sx={{ flex: 1, minHeight: 0 }}>
              <ComfyProviderSettingsPanel
                providers={comfyProviders}
                activeProviderId={String(data?.activeComfyProviderId || '')}
                draft={comfyProviderDraft}
                sortMode={comfyProviderSortMode}
                pingByProviderId={state.comfy.pingByProviderId}
                onSortModeChange={onComfyProviderSortModeChange}
                onSelectProvider={(providerId) => {
                  onResetComfyDraftOverride()
                  void controller.setActiveComfyProviderId(providerId)
                }}
                onMoveProvider={onMoveComfyProvider}
                onAddProvider={() => {
                  onResetComfyDraftOverride()
                  void controller.addComfyProvider()
                }}
                onDuplicateProvider={(targetProvider) => {
                  onResetComfyDraftOverride()
                  void controller.duplicateComfyProvider(
                    String(targetProvider?.id || ''),
                    comfyProvider && targetProvider?.id === comfyProvider.id ? (comfyProviderDraft || {}) : undefined,
                  )
                }}
                onDeleteProvider={(targetProvider) =>
                  onComfyProviderDeleteConfirmChange({
                    open: true,
                    providerId: String(targetProvider?.id || ''),
                    name: String(targetProvider?.name || ''),
                  })
                }
                onTestProvider={(targetProvider) => {
                  const effective =
                    comfyProvider && targetProvider?.id === comfyProvider.id && comfyProviderDraft
                      ? { ...targetProvider, ...comfyProviderDraft }
                      : targetProvider
                  void controller.pingComfyProvider(effective)
                }}
                deleteDisabled={!comfyProvider || comfyProviders.length <= 1}
                onDraftChange={onComfyDraftChange}
              />
            </Box>
          ) : null}

          {settingsTab === 'draw' ? (
            <OverlayScrollArea sx={{ flex: 1, minHeight: 0 }} contentSx={{ pr: 1.5, pb: 0.5, boxSizing: 'border-box' }}>
              <Stack spacing={2}>
                <FormControlLabel
                  control={
                    <Switch
                      checked={!!drawSettingsDraft?.autoSave}
                      onChange={(e) => onDrawSettingsDraftChange((d: any) => ({ ...(d || {}), autoSave: e.target.checked }))}
                    />
                  }
                  label="生成后自动保存到输出目录（由后台执行写入）"
                />
                <FormControlLabel
                  control={
                    <Switch
                      checked={!!drawSettingsDraft?.shrinkRefImages}
                      onChange={(e) => onDrawSettingsDraftChange((d: any) => ({ ...(d || {}), shrinkRefImages: e.target.checked }))}
                    />
                  }
                  label="参考图自动压缩（更稳/更省流量）"
                />
                <FormControlLabel
                  control={
                    <Switch
                      checked={!!drawSettingsDraft?.debugMode}
                      onChange={(e) => onDrawSettingsDraftChange((d: any) => ({ ...(d || {}), debugMode: e.target.checked }))}
                    />
                  }
                  label="调试模式（顶部显示请求/响应查看按钮）"
                />
                <Stack direction="row" spacing={2}>
                  <TextField
                    size="small"
                    label="提示词历史上限"
                    value={drawSettingsDraft?.promptHistoryLimit ?? ''}
                    onChange={(e) => onDrawSettingsDraftChange((d: any) => ({ ...(d || {}), promptHistoryLimit: e.target.value }))}
                    sx={{ width: 220 }}
                    inputProps={{ inputMode: 'numeric' }}
                  />
                  <TextField
                    size="small"
                    label="任务记录上限"
                    value={drawSettingsDraft?.taskHistoryLimit ?? ''}
                    onChange={(e) => onDrawSettingsDraftChange((d: any) => ({ ...(d || {}), taskHistoryLimit: e.target.value }))}
                    sx={{ width: 220 }}
                    inputProps={{ inputMode: 'numeric' }}
                  />
                  <TextField
                    size="small"
                    type="number"
                    label="全局请求超时（秒）"
                    value={drawSettingsDraft?.requestTimeoutSec ?? ''}
                    onChange={(e) => onDrawSettingsDraftChange((d: any) => ({ ...(d || {}), requestTimeoutSec: e.target.value }))}
                    helperText={`全局生效，默认 ${DEFAULT_REQUEST_TIMEOUT_SEC} 秒`}
                    sx={{ width: 260 }}
                    inputProps={{ inputMode: 'numeric', min: MIN_REQUEST_TIMEOUT_SEC, step: 1 }}
                  />
                </Stack>

                <Stack direction="row" spacing={1}>
                  <Button variant="outlined" startIcon={<FolderOpenRoundedIcon />} onClick={() => void controller.pickOutputDir()}>
                    选择输出目录
                  </Button>
                  <Button variant="outlined" onClick={() => void controller.openOutputDir()}>
                    打开输出目录
                  </Button>
                  <Box sx={{ flex: 1 }} />
                  <Button color="error" variant="outlined" onClick={() => void controller.clearPromptHistory()}>
                    清空提示词历史
                  </Button>
                </Stack>
              </Stack>
            </OverlayScrollArea>
          ) : null}

          {settingsTab === 'external' ? (
            <OverlayScrollArea sx={{ flex: 1, minHeight: 0 }} contentSx={{ pr: 1.5, pb: 0.5, boxSizing: 'border-box' }}>
              <ExternalAccessSettingsPanel gateway={gateway} />
            </OverlayScrollArea>
          ) : null}
        </DialogContent>
        <DialogActions sx={{ flex: '0 0 auto' }}>
          <Button
            onClick={() => {
              onResetComfyDraftOverride()
              onClose()
            }}
          >
            关闭
          </Button>
          {settingsTab !== 'external' ? (
            <Button
              variant="contained"
              onClick={() => {
                let task: Promise<void> | null = null
                if (settingsTab === 'provider' && provider) {
                  task = controller.saveProvider(provider.id, providerDraft || {})
                } else if (settingsTab === 'comfyui' && comfyProvider) {
                  task = controller.saveComfyProvider(comfyProvider.id, comfyProviderDraft || {}).then(() => {
                    onResetComfyDraftOverride()
                  })
                } else if (settingsTab === 'draw') {
                  task = controller.saveDrawSettings({
                    autoSave: !!drawSettingsDraft?.autoSave,
                    shrinkRefImages: !!drawSettingsDraft?.shrinkRefImages,
                    debugMode: !!drawSettingsDraft?.debugMode,
                    promptHistoryLimit: Number(drawSettingsDraft?.promptHistoryLimit),
                    taskHistoryLimit: Number(drawSettingsDraft?.taskHistoryLimit),
                    requestTimeoutSec: Number(drawSettingsDraft?.requestTimeoutSec),
                  })
                }
                if (!task) return
                void task.then(() => host.toast('保存成功'))
              }}
            >
              保存
            </Button>
          ) : null}
        </DialogActions>
      </Dialog>
    </>
  )
}
