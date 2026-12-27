import * as React from 'react'
import {
  Alert,
  AppBar,
  Badge,
  Box,
  Button,
  Chip,
  FormControl,
  IconButton,
  InputLabel,
  Menu,
  MenuItem,
  Paper,
  Select,
  Stack,
  TextField,
  Tooltip,
  Typography,
} from '@mui/material'
import ArrowBackRoundedIcon from '@mui/icons-material/ArrowBackRounded'
import BugReportRoundedIcon from '@mui/icons-material/BugReportRounded'
import CollectionsRoundedIcon from '@mui/icons-material/CollectionsRounded'
import ContentCopyRoundedIcon from '@mui/icons-material/ContentCopyRounded'
import ContentPasteRoundedIcon from '@mui/icons-material/ContentPasteRounded'
import DeleteRoundedIcon from '@mui/icons-material/DeleteRounded'
import FolderOpenRoundedIcon from '@mui/icons-material/FolderOpenRounded'
import HistoryRoundedIcon from '@mui/icons-material/HistoryRounded'
import ImageRoundedIcon from '@mui/icons-material/ImageRounded'
import InfoRoundedIcon from '@mui/icons-material/InfoRounded'
import KeyboardArrowDownRoundedIcon from '@mui/icons-material/KeyboardArrowDownRounded'
import KeyboardArrowUpRoundedIcon from '@mui/icons-material/KeyboardArrowUpRounded'
import MoreHorizRoundedIcon from '@mui/icons-material/MoreHorizRounded'
import NavigateBeforeRoundedIcon from '@mui/icons-material/NavigateBeforeRounded'
import NavigateNextRoundedIcon from '@mui/icons-material/NavigateNextRounded'
import PhotoLibraryRoundedIcon from '@mui/icons-material/PhotoLibraryRounded'
import RestartAltRoundedIcon from '@mui/icons-material/RestartAltRounded'
import SaveRoundedIcon from '@mui/icons-material/SaveRounded'
import SettingsRoundedIcon from '@mui/icons-material/SettingsRounded'
import TaskAltRoundedIcon from '@mui/icons-material/TaskAltRounded'
import type { AiDrawGateway } from '../../gateway/types'
import type { AiDrawController, AiDrawControllerState } from '../../controller/createController'
import {
  UI_MODE_COMFYUI,
  UI_MODE_LOCAL_EDIT,
  UI_MODE_NORMAL,
  type AiDrawComfyProvider,
  type AiDrawProvider,
  type UiMode,
} from '../../core/schema'
import { OverlayScrollArea } from '../components/OverlayScrollArea'
import { ComfyWorkspacePanel } from '../components/ComfyWorkspacePanel'
import { StandaloneWindowControls } from '../components/StandaloneWindowControls'
import { EditImageSelector } from '../components/EditImageSelector'

export type WorkspacePanelsProps = {
  gateway: AiDrawGateway
  controller: AiDrawController
  state: AiDrawControllerState
  uiMode: UiMode
  autoSave: boolean
  provider: AiDrawProvider | null
  providers: AiDrawProvider[]
  comfyProviders: AiDrawComfyProvider[]
  promptInputRef: React.RefObject<HTMLTextAreaElement | null>
  imageIndexText: string
  canImagePrev: boolean
  canImageNext: boolean
  normalMoreAnchorEl: HTMLElement | null
  onNormalMoreAnchorChange: (el: HTMLElement | null) => void
  onTopbarPointerDown: (e: React.PointerEvent) => void
  onOpenTaskPopover: (el: HTMLElement) => void
  onOpenDebugDialog: () => void
  onOpenProviderSettings: () => void
  onOpenComfyProviderSettings: () => void
  onOpenDrawSettings: () => void
  onOpenPromptLib: () => void
  onOpenPromptHistory: () => void
  onOpenRefLibrary: () => void
  onOpenImageGallery: () => void
  onOpenDeleteConfirm: () => void
  onOpenImageDetail: (el: HTMLElement) => void
  onNudgeBatch: (delta: number) => void
  onPaste: (e: React.ClipboardEvent) => void
  onOpenRefImagesLightbox: (refId: string) => void
}

export function WorkspacePanels(props: WorkspacePanelsProps) {
  const {
    gateway,
    controller,
    state,
    uiMode,
    autoSave,
    provider,
    providers,
    comfyProviders,
    promptInputRef,
    imageIndexText,
    canImagePrev,
    canImageNext,
    normalMoreAnchorEl,
    onNormalMoreAnchorChange,
    onTopbarPointerDown,
    onOpenTaskPopover,
    onOpenDebugDialog,
    onOpenProviderSettings,
    onOpenComfyProviderSettings,
    onOpenDrawSettings,
    onOpenPromptLib,
    onOpenPromptHistory,
    onOpenRefLibrary,
    onOpenImageGallery,
    onOpenDeleteConfirm,
    onOpenImageDetail,
    onNudgeBatch,
    onPaste,
    onOpenRefImagesLightbox,
  } = props
  const { host, windowControls } = gateway
  const data = state.data

  return (
    <Box sx={{ height: '100%', width: '100%', display: 'flex', flexDirection: 'column' }}>
      <AppBar position="static" color="transparent" elevation={0}>
        <Box onPointerDown={onTopbarPointerDown} sx={{ height: 52, px: 1.5, display: 'flex', alignItems: 'center', gap: 1 }}>
          <Tooltip title="返回主页">
            <IconButton
              size="small"
              onClick={() => {
                try {
                  void host.back()
                } catch (e: any) {
                  host.toast(String(e?.message || e || '返回失败'))
                }
              }}
              aria-label="返回主页"
            >
              <ArrowBackRoundedIcon fontSize="small" />
            </IconButton>
          </Tooltip>

          <Typography sx={{ fontWeight: 800, fontSize: 14, flexShrink: 0 }}>AI 绘图</Typography>

          <Box
            role="group"
            aria-label="切换绘图模式"
            sx={{
              display: 'inline-flex',
              alignItems: 'center',
              p: 0.35,
              borderRadius: 999,
              bgcolor: '#f0eee6',
              gap: 0.25,
            }}
          >
            {(
              [
                { mode: UI_MODE_NORMAL, label: '普通' },
                { mode: UI_MODE_LOCAL_EDIT, label: '局部' },
                { mode: UI_MODE_COMFYUI, label: 'ComfyUI' },
              ] as const
            ).map((item) => {
              const active = uiMode === item.mode
              return (
                <Button
                  key={item.mode}
                  size="small"
                  variant={active ? 'contained' : 'text'}
                  onClick={() => void controller.setUiMode(item.mode)}
                  sx={{
                    minWidth: 0,
                    px: 1.25,
                    py: 0.3,
                    borderRadius: 999,
                    fontSize: 12,
                    fontWeight: active ? 700 : 600,
                    color: active ? '#fff' : 'text.secondary',
                    boxShadow: 'none',
                    '&:hover': active ? { boxShadow: 'none' } : { bgcolor: 'rgba(20, 20, 19, 0.05)' },
                  }}
                >
                  {item.label}
                </Button>
              )
            })}
          </Box>

          <Box sx={{ flex: 1 }} />

          <Tooltip title="任务列表">
            <IconButton size="small" onClick={(e) => onOpenTaskPopover(e.currentTarget)} aria-label="打开任务列表">
              <Badge color="primary" badgeContent={state.tasks.length ? state.tasks.length : 0} invisible={!state.tasks.length}>
                <TaskAltRoundedIcon fontSize="small" />
              </Badge>
            </IconButton>
          </Tooltip>

          {data?.debugMode ? (
            <Tooltip title="调试信息">
              <IconButton
                size="small"
                onClick={onOpenDebugDialog}
                aria-label="查看调试信息"
                color={state.lastDebugRecord ? 'primary' : 'default'}
              >
                <BugReportRoundedIcon fontSize="small" />
              </IconButton>
            </Tooltip>
          ) : null}

          <Tooltip title="设置">
            <IconButton
              size="small"
              onClick={uiMode === UI_MODE_COMFYUI ? onOpenComfyProviderSettings : onOpenProviderSettings}
              aria-label="打开设置"
            >
              <SettingsRoundedIcon fontSize="small" />
            </IconButton>
          </Tooltip>

          {windowControls?.standalone ? <StandaloneWindowControls actions={windowControls.actions} /> : null}
        </Box>
      </AppBar>

      <Box sx={{ flex: 1, minHeight: 0, display: 'flex', gap: 2, p: 2 }}>
        <Paper sx={{ width: 420, p: 1.5, display: 'flex', flexDirection: 'column', gap: 1.5, minHeight: 0, overflow: 'hidden' }}>
          {state.loading ? <Typography sx={{ fontSize: 13, color: 'text.secondary' }}>加载中…</Typography> : null}

          {uiMode === UI_MODE_COMFYUI ? (
            <ComfyWorkspacePanel
              providers={comfyProviders}
              activeProviderId={String(data?.activeComfyProviderId || '')}
              workflows={state.comfy.workflows}
              preserveSubfolder={state.comfy.preserveSubfolder}
              pingByProviderId={state.comfy.pingByProviderId}
              objectInfoByProviderId={state.comfy.objectInfoByProviderId}
              uploadImagesByKey={state.comfy.uploadImagesByKey}
              liveProgress={state.comfy.liveProgress}
              submitting={state.submitting}
              error={state.error}
              promptLibrary={state.promptLib.data}
              refLibraryPaths={Array.isArray(state.refLibrary.paths) ? state.refLibrary.paths : []}
              refLibraryItemsByPath={state.refLibrary.itemsByPath || {}}
              onEnsureRefLoaded={(p) => controller.ensureRefLibraryItemLoaded(p)}
              onOpenComfySettings={onOpenComfyProviderSettings}
              onSelectProvider={(providerId) => void controller.setActiveComfyProviderId(providerId)}
              onSyncObjectInfo={() => void controller.syncComfyObjectInfo()}
              onImportWorkflow={(rawText, name) => controller.importComfyWorkflow(rawText, name)}
              onSelectWorkflow={(workflowId) => void controller.setActiveComfyWorkflowId(workflowId)}
              onDeleteWorkflow={(workflowId) => void controller.deleteComfyWorkflow(workflowId)}
              onUpdateParams={(workflowId, params) => void controller.updateComfyParams(workflowId, params)}
              onChangeParamValue={(key, value) => controller.setComfyParamValue(key, value)}
              onResetParamValues={() => void controller.resetComfyParamValues()}
              onChangePreserveSubfolder={(enabled) => controller.setComfyPreserveSubfolder(enabled)}
              onPickImageInput={(key) => void controller.pickComfyImageInput(key)}
              onPickImageFromRefLibrary={(key, p) => void controller.setComfyImageInputFromRefLibrary(key, p)}
              onClearImageInput={(key) => controller.clearComfyImageInput(key)}
              onGenerate={() => void controller.generateComfy()}
              onCancelTask={(taskId) => void controller.cancelTask(taskId)}
            />
          ) : (
            <>
              <Stack direction="row" spacing={1} alignItems="center">
                <FormControl size="small" fullWidth>
                  <InputLabel id="ai-draw-provider-label">供应商</InputLabel>
                  <Select
                    labelId="ai-draw-provider-label"
                    label="供应商"
                    value={String(data?.activeProviderId || '')}
                    onChange={(e) => void controller.setActiveProviderId(String(e.target.value || ''))}
                  >
                    {providers.map((p) => (
                      <MenuItem key={p.id} value={p.id}>
                        {p.name || '供应商'}
                      </MenuItem>
                    ))}
                  </Select>
                </FormControl>
              </Stack>

              <Stack direction="row" spacing={1}>
                <FormControl size="small" sx={{ flex: 1 }}>
                  <InputLabel id="ai-draw-model-label">模型</InputLabel>
                  <Select
                    labelId="ai-draw-model-label"
                    label="模型"
                    value={String((provider as any)?.model || '')}
                    onChange={(e) => (provider ? void controller.saveProvider(provider.id, { model: String(e.target.value || '') }) : undefined)}
                  >
                    {(Array.isArray((provider as any)?.models) ? (provider as any).models : []).map((m: string) => (
                      <MenuItem key={m} value={m}>
                        {m}
                      </MenuItem>
                    ))}
                    <MenuItem value="__custom__">自定义…</MenuItem>
                  </Select>
                </FormControl>

                <Box sx={{ display: 'flex', alignItems: 'stretch', gap: 0.75 }}>
                  <TextField
                    size="small"
                    label="批量"
                    value={state.batchCount}
                    onChange={(e) => controller.setBatchCount(e.target.value)}
                    sx={{ width: 72 }}
                    inputProps={{ inputMode: 'numeric' }}
                  />
                  <Box sx={{ display: 'flex', flexDirection: 'column', gap: 0.5 }}>
                    <IconButton size="small" onClick={() => onNudgeBatch(1)} aria-label="批量加一" sx={{ p: 0.5 }}>
                      <KeyboardArrowUpRoundedIcon fontSize="small" />
                    </IconButton>
                    <IconButton size="small" onClick={() => onNudgeBatch(-1)} aria-label="批量减一" sx={{ p: 0.5 }}>
                      <KeyboardArrowDownRoundedIcon fontSize="small" />
                    </IconButton>
                  </Box>
                </Box>
              </Stack>

              {String((provider as any)?.model || '') === '__custom__' ? (
                <TextField
                  size="small"
                  label="自定义模型"
                  value={String((provider as any)?.customModel || '')}
                  onChange={(e) => (provider ? void controller.saveProvider(provider.id, { customModel: e.target.value }) : undefined)}
                />
              ) : null}

              <TextField
                label={uiMode === UI_MODE_LOCAL_EDIT ? '修改要求' : '提示词'}
                value={state.prompt}
                onChange={(e) => controller.setPrompt(e.target.value)}
                onPaste={onPaste}
                multiline
                rows={9}
                placeholder={uiMode === UI_MODE_LOCAL_EDIT ? '例如：把选区改成落日油画风，保持结构不变…' : '例如：一只橘猫坐在书桌前，暖色调，插画风…'}
                inputRef={promptInputRef}
              />

              <Stack direction="row" spacing={1} alignItems="center">
                <Button size="small" variant="contained" onClick={() => controller.switchPromptHistory(-1)} disabled={!state.promptHistory.length}>
                  ← 上一条
                </Button>
                <Button size="small" variant="contained" onClick={() => controller.switchPromptHistory(1)} disabled={!state.promptHistory.length}>
                  下一条 →
                </Button>

                <Button size="small" variant="contained" onClick={onOpenPromptLib} aria-label="打开提示词收藏夹">
                  提示词收藏夹
                </Button>

                <Tooltip title="提示词历史">
                  <span>
                    <IconButton
                      size="small"
                      onClick={onOpenPromptHistory}
                      disabled={!state.promptHistory.length}
                      aria-label="打开提示词历史"
                    >
                      <HistoryRoundedIcon fontSize="small" />
                    </IconButton>
                  </span>
                </Tooltip>
                <Box sx={{ flex: 1 }} />
              </Stack>

              <Stack spacing={1}>
                <Stack direction="row" spacing={1} alignItems="center">
                  <Button size="small" variant="outlined" onClick={() => void controller.pickRefImages()}>
                    添加参考图
                  </Button>
                  <Button size="small" variant="outlined" startIcon={<PhotoLibraryRoundedIcon fontSize="small" />} onClick={onOpenRefLibrary}>
                    参考图库
                  </Button>
                  <Button size="small" variant="outlined" onClick={() => controller.clearRefImages()} disabled={!state.refImages.length}>
                    清空参考图
                  </Button>
                  <Box sx={{ flex: 1 }} />
                  <Chip size="small" variant="outlined" label={`${state.refImages.length}/8`} />
                </Stack>

                {state.refImages.length ? (
                  <OverlayScrollArea
                    axis="x"
                    fill={false}
                    sx={{ width: '100%', height: 84 }}
                    contentSx={{ pb: 1 }}
                    thumbWidth={6}
                    thumbMinHeight={18}
                  >
                    <Stack direction="row" spacing={1} sx={{ width: 'max-content', pr: 1 }}>
                      {state.refImages.map((img) => (
                        <Box key={img.id} sx={{ position: 'relative', width: 72, height: 72, flex: '0 0 auto' }}>
                          <Box
                            component="img"
                            src={img.dataUrl}
                            alt={img.name || '参考图'}
                            onClick={(e) => {
                              if (!e.ctrlKey) return
                              e.preventDefault()
                              e.stopPropagation()
                              onOpenRefImagesLightbox(String((img as any)?.id || ''))
                            }}
                            sx={{ width: '100%', height: '100%', objectFit: 'cover', borderRadius: 2, cursor: 'pointer' }}
                          />
                          <IconButton
                            size="small"
                            onClick={(e) => {
                              e.preventDefault()
                              e.stopPropagation()
                              controller.removeRefImage(img.id)
                            }}
                            sx={{ position: 'absolute', right: 2, top: 2, bgcolor: 'rgba(250,249,245,0.92)' }}
                            aria-label="移除参考图"
                          >
                            <DeleteRoundedIcon fontSize="inherit" />
                          </IconButton>
                        </Box>
                      ))}
                    </Stack>
                  </OverlayScrollArea>
                ) : null}
              </Stack>

              <Button
                variant="contained"
                disabled={state.submitting}
                onClick={() => void controller.generate()}
                sx={{ py: 1.1, fontWeight: 800 }}
              >
                {state.submitting ? '提交中…' : uiMode === UI_MODE_LOCAL_EDIT ? '开始局部修改' : '生成'}
              </Button>

              {state.error ? (
                <Alert severity="error" sx={{ whiteSpace: 'pre-wrap' }}>
                  {state.error}
                </Alert>
              ) : null}
            </>
          )}
        </Paper>

        <Paper sx={{ flex: 1, minWidth: 0, minHeight: 0, display: 'flex', flexDirection: 'column', overflow: 'hidden' }}>
          <Box sx={{ p: 1.5 }}>
            <Stack direction="row" spacing={1} alignItems="center">
              <Tooltip title="上一张">
                <span>
                  <IconButton size="small" disabled={!canImagePrev} onClick={() => void controller.switchImageHistory(-1)}>
                    <NavigateBeforeRoundedIcon fontSize="small" />
                  </IconButton>
                </span>
              </Tooltip>
              <Tooltip title="下一张">
                <span>
                  <IconButton size="small" disabled={!canImageNext} onClick={() => void controller.switchImageHistory(1)}>
                    <NavigateNextRoundedIcon fontSize="small" />
                  </IconButton>
                </span>
              </Tooltip>

              <Chip size="small" variant="outlined" label={imageIndexText} />

              <Tooltip title="批量预览">
                <span>
                  <IconButton
                    size="small"
                    onClick={onOpenImageGallery}
                    disabled={!state.imageHistory.length}
                    aria-label="打开图片批量预览"
                  >
                    <CollectionsRoundedIcon fontSize="small" />
                  </IconButton>
                </span>
              </Tooltip>

              <Box sx={{ flex: 1 }} />

              <Tooltip title="复制图片">
                <span>
                  <IconButton size="small" disabled={!state.imageDataUrl} onClick={() => void controller.copyImage()}>
                    <ContentCopyRoundedIcon fontSize="small" />
                  </IconButton>
                </span>
              </Tooltip>

              {uiMode !== UI_MODE_LOCAL_EDIT ? (
                <>
                  <Tooltip title="更多">
                    <span>
                      <IconButton
                        size="small"
                        disabled={!state.savedPath}
                        onClick={(e) => onNormalMoreAnchorChange(e.currentTarget)}
                        aria-label="更多操作"
                      >
                        <MoreHorizRoundedIcon fontSize="small" />
                      </IconButton>
                    </span>
                  </Tooltip>

                  <Menu
                    open={!!normalMoreAnchorEl}
                    anchorEl={normalMoreAnchorEl}
                    onClose={() => onNormalMoreAnchorChange(null)}
                    anchorOrigin={{ vertical: 'bottom', horizontal: 'right' }}
                    transformOrigin={{ vertical: 'top', horizontal: 'right' }}
                  >
                    <MenuItem
                      onClick={() => {
                        onNormalMoreAnchorChange(null)
                        onOpenDeleteConfirm()
                      }}
                      sx={{ color: 'error.main' }}
                    >
                      删除
                    </MenuItem>
                  </Menu>
                </>
              ) : null}

              <Tooltip title="详情">
                <span>
                  <IconButton
                    size="small"
                    disabled={!state.imageDataUrl && !state.savedPath}
                    onClick={(e) => onOpenImageDetail(e.currentTarget)}
                    aria-label="打开详情"
                  >
                    <Badge color="primary" variant="dot" invisible={!(state.savedPath || (autoSave && state.imageDataUrl))}>
                      <InfoRoundedIcon fontSize="small" />
                    </Badge>
                  </IconButton>
                </span>
              </Tooltip>

              <Tooltip title={autoSave ? '自动保存已开启（手动保存可关闭自动保存）' : '保存图片'}>
                <span>
                  <IconButton size="small" disabled={!state.imageDataUrl || autoSave} onClick={() => void controller.saveImage()}>
                    <SaveRoundedIcon fontSize="small" />
                  </IconButton>
                </span>
              </Tooltip>

              <Tooltip title="打开输出目录">
                <IconButton size="small" onClick={() => void controller.openOutputDir()}>
                  <FolderOpenRoundedIcon fontSize="small" />
                </IconButton>
              </Tooltip>
            </Stack>
          </Box>
          <OverlayScrollArea
            sx={{ flex: 1, minHeight: 0 }}
            contentSx={{
              p: 1.5,
              display: 'flex',
              flexDirection: 'column',
              gap: 1.5,
              overflowY: 'auto',
              overscrollBehavior: 'contain',
            }}
          >
            {uiMode === UI_MODE_LOCAL_EDIT ? (
              <>
                <Stack direction="row" spacing={1} alignItems="center">
                  <Typography sx={{ fontSize: 12, color: 'text.secondary' }}>底图（框选区域在这里）</Typography>
                  <Box sx={{ flex: 1 }} />
                  <Button
                    size="small"
                    variant="outlined"
                    startIcon={<ImageRoundedIcon fontSize="small" />}
                    onClick={() => void controller.pickEditImage()}
                  >
                    选择底图
                  </Button>
                  <Button
                    size="small"
                    variant="outlined"
                    startIcon={<ContentPasteRoundedIcon fontSize="small" />}
                    onClick={() => void controller.importClipboardImageAsEditBase()}
                  >
                    粘贴底图
                  </Button>
                  <Button
                    size="small"
                    variant="outlined"
                    startIcon={<RestartAltRoundedIcon />}
                    onClick={() => controller.clearEditImage()}
                    disabled={!state.edit.baseDataUrl}
                  >
                    清空
                  </Button>
                  <Button
                    size="small"
                    variant="outlined"
                    onClick={() => controller.setEditSelection(null)}
                    disabled={!state.edit.sel}
                  >
                    清空选区
                  </Button>
                </Stack>

                {state.edit.baseDataUrl ? (
                  <EditImageSelector dataUrl={state.edit.baseDataUrl} sel={state.edit.sel} onSelChange={controller.setEditSelection} />
                ) : (
                  <Box
                    sx={{
                      minHeight: 260,
                      flexShrink: 0,
                      borderRadius: 4,
                      bgcolor: '#fff',
                      display: 'flex',
                      alignItems: 'center',
                      justifyContent: 'center',
                    }}
                  >
                    <Typography sx={{ fontSize: 13, color: 'text.secondary' }}>请选择一张底图，然后拖拽框选区域。</Typography>
                  </Box>
                )}

                <Typography sx={{ fontSize: 12, color: 'text.secondary' }}>输出（在底部，不会替换底图与选区）</Typography>
                <Box
                  sx={{
                    minHeight: 220,
                    flexShrink: 0,
                    borderRadius: 4,
                    bgcolor: '#fff',
                    display: 'flex',
                    alignItems: 'center',
                    justifyContent: 'center',
                    overflow: 'hidden',
                  }}
                >
                  {state.imageDataUrl ? (
                    <Box component="img" src={state.imageDataUrl} alt="局部输出结果" sx={{ display: 'block', width: '100%', height: 'auto' }} />
                  ) : (
                    <Typography sx={{ fontSize: 13, color: 'text.secondary' }}>暂无输出图片</Typography>
                  )}
                </Box>
              </>
            ) : (
              <Box
                sx={{
                  flex: 1,
                  minHeight: 420,
                  borderRadius: 4,
                  bgcolor: '#fff',
                  display: 'flex',
                  alignItems: 'center',
                  justifyContent: 'center',
                  overflow: 'hidden',
                }}
              >
                {state.imageDataUrl ? (
                  <Box component="img" src={state.imageDataUrl} alt="生成结果" sx={{ maxWidth: '100%', maxHeight: '100%', objectFit: 'contain' }} />
                ) : (
                  <Typography sx={{ fontSize: 13, color: 'text.secondary' }}>暂无图片</Typography>
                )}
              </Box>
            )}

            <Stack direction="row" spacing={1}>
              <Button size="small" variant="outlined" onClick={() => void controller.refreshImageHistory()}>
                刷新输出
              </Button>
              <Button size="small" variant="outlined" onClick={onOpenDrawSettings}>
                绘图设置
              </Button>
            </Stack>
          </OverlayScrollArea>
        </Paper>
      </Box>
    </Box>
  )
}
