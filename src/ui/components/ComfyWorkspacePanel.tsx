import * as React from 'react'
import CasinoRoundedIcon from '@mui/icons-material/CasinoRounded'
import DeleteOutlineRoundedIcon from '@mui/icons-material/DeleteOutlineRounded'
import FileUploadRoundedIcon from '@mui/icons-material/FileUploadRounded'
import ImageRoundedIcon from '@mui/icons-material/ImageRounded'
import PhotoLibraryRoundedIcon from '@mui/icons-material/PhotoLibraryRounded'
import RefreshRoundedIcon from '@mui/icons-material/RefreshRounded'
import RestartAltRoundedIcon from '@mui/icons-material/RestartAltRounded'
import SettingsRoundedIcon from '@mui/icons-material/SettingsRounded'
import TuneRoundedIcon from '@mui/icons-material/TuneRounded'
import BookmarkBorderRoundedIcon from '@mui/icons-material/BookmarkBorderRounded'
import {
  Alert,
  Box,
  Button,
  Checkbox,
  Chip,
  Dialog,
  DialogActions,
  DialogContent,
  DialogTitle,
  FormControl,
  FormControlLabel,
  IconButton,
  InputLabel,
  LinearProgress,
  MenuItem,
  Paper,
  Select,
  Slider,
  Stack,
  Switch,
  TextField,
  Tooltip,
  Typography,
} from '@mui/material'
import type { AiDrawComfyProvider, PromptLibraryV1 } from '../../core/schema'
import {
  isCommonComfyParam,
  randomComfySeed,
  resolveComfyFieldSchema,
  type ComfyParamConfig,
  type ComfyWorkflowLibraryV1,
  type ComfyWorkflowTemplate,
} from '../../core/comfyui'
import type { ComfyPingState } from './ComfyProviderSettingsPanel'
import { OverlayScrollArea } from './OverlayScrollArea'

type ComfyWorkspacePanelProps = {
  providers: AiDrawComfyProvider[]
  activeProviderId: string
  workflows: ComfyWorkflowLibraryV1
  preserveSubfolder: boolean
  pingByProviderId: Record<string, ComfyPingState>
  objectInfoByProviderId: Record<string, { loading: boolean; data: Record<string, unknown>; totalNodeTypes: number; error: string }>
  uploadImagesByKey: Record<string, { name: string; dataUrl: string }>
  liveProgress: { taskId: string; message: string; progress: number | null } | null
  submitting: boolean
  error: string
  promptLibrary: PromptLibraryV1 | null
  refLibraryPaths: string[]
  refLibraryItemsByPath: Record<string, { dataUrl: string; loading: boolean; error: string }>
  onEnsureRefLoaded: (path: string) => void
  onOpenComfySettings: () => void
  onSelectProvider: (providerId: string) => void
  onSyncObjectInfo: () => void
  onImportWorkflow: (rawText: string, name?: string) => Promise<void>
  onSelectWorkflow: (workflowId: string) => void
  onDeleteWorkflow: (workflowId: string) => void
  onUpdateParams: (workflowId: string, params: ComfyParamConfig[]) => void
  onChangeParamValue: (key: string, value: unknown) => void
  onResetParamValues: () => void
  onChangePreserveSubfolder: (enabled: boolean) => void
  onPickImageInput: (key: string) => void
  onPickImageFromRefLibrary: (key: string, path: string) => void
  onClearImageInput: (key: string) => void
  onGenerate: () => void
  onCancelTask: (taskId: string) => void
}

export function ComfyWorkspacePanel(props: ComfyWorkspacePanelProps) {
  const {
    providers,
    activeProviderId,
    workflows,
    preserveSubfolder,
    pingByProviderId,
    objectInfoByProviderId,
    uploadImagesByKey,
    liveProgress,
    submitting,
    error,
    promptLibrary,
    refLibraryPaths,
    refLibraryItemsByPath,
    onEnsureRefLoaded,
    onOpenComfySettings,
    onSelectProvider,
    onSyncObjectInfo,
    onImportWorkflow,
    onSelectWorkflow,
    onDeleteWorkflow,
    onUpdateParams,
    onChangeParamValue,
    onResetParamValues,
    onChangePreserveSubfolder,
    onPickImageInput,
    onPickImageFromRefLibrary,
    onClearImageInput,
    onGenerate,
    onCancelTask,
  } = props

  const fileInputRef = React.useRef<HTMLInputElement | null>(null)
  const [importOpen, setImportOpen] = React.useState(false)
  const [importName, setImportName] = React.useState('')
  const [importJson, setImportJson] = React.useState('')
  const [importError, setImportError] = React.useState('')

  const [configOpen, setConfigOpen] = React.useState(false)
  const [configDraft, setConfigDraft] = React.useState<ComfyParamConfig[]>([])
  const [configQuery, setConfigQuery] = React.useState('')

  const [promptPickerKey, setPromptPickerKey] = React.useState('')
  const [refPickerKey, setRefPickerKey] = React.useState('')

  const activeWorkflow: ComfyWorkflowTemplate | null = React.useMemo(
    () => workflows.workflows.find((w) => w.id === workflows.activeWorkflowId) || workflows.workflows[0] || null,
    [workflows.activeWorkflowId, workflows.workflows],
  )

  const activeProvider = React.useMemo(
    () => providers.find((p) => p.id === activeProviderId) || providers[0] || null,
    [activeProviderId, providers],
  )

  const activeObjInfoState = activeProvider ? objectInfoByProviderId[activeProvider.id] : undefined
  const activePingState = activeProvider ? pingByProviderId[activeProvider.id] : undefined
  const liveObjectInfo = activeObjInfoState?.data || null

  const visibleParams = React.useMemo(() => {
    if (!activeWorkflow) return []
    return activeWorkflow.params.filter((p) => p.visible).sort((a, b) => a.order - b.order)
  }, [activeWorkflow])

  const openParamConfig = () => {
    if (!activeWorkflow) return
    setConfigDraft(activeWorkflow.params.map((p) => ({ ...p })))
    setConfigQuery('')
    setConfigOpen(true)
  }

  const handleImportFileChange = (event: React.ChangeEvent<HTMLInputElement>) => {
    const file = event.target.files?.[0]
    event.target.value = ''
    if (!file) return
    const reader = new FileReader()
    reader.onload = () => {
      const text = String(reader.result || '')
      void onImportWorkflow(text, file.name).catch((e: any) => {
        setImportName(file.name.replace(/\.json$/i, ''))
        setImportJson(text)
        setImportError(String(e?.message || e || '导入失败'))
        setImportOpen(true)
      })
    }
    reader.readAsText(file)
  }

  const handleConfirmPasteImport = () => {
    setImportError('')
    void onImportWorkflow(importJson, importName || '自定义工作流')
      .then(() => {
        setImportOpen(false)
        setImportName('')
        setImportJson('')
      })
      .catch((e: any) => {
        setImportError(String(e?.message || e || '解析失败'))
      })
  }

  const filteredConfigDraft = React.useMemo(() => {
    const q = configQuery.trim().toLowerCase()
    if (!q) return configDraft
    return configDraft.filter(
      (p) =>
        p.label.toLowerCase().includes(q) ||
        p.inputName.toLowerCase().includes(q) ||
        p.nodeTitle.toLowerCase().includes(q) ||
        p.nodeType.toLowerCase().includes(q),
    )
  }, [configDraft, configQuery])

  const allPrompts = React.useMemo(() => {
    const folders = promptLibrary?.folders || []
    return folders.flatMap((folder) =>
      (folder.prompts || []).map((p) => ({ id: p.id, folderName: folder.name, text: p.text })),
    )
  }, [promptLibrary])

  return (
    <Box sx={{ display: 'flex', flexDirection: 'column', gap: 1.25, flex: 1, minHeight: 0 }}>
      <input
        ref={fileInputRef}
        type="file"
        accept=".json,application/json"
        style={{ display: 'none' }}
        onChange={handleImportFileChange}
      />

      {/* 1. ComfyUI 专属供应商选择 + 实时同步 */}
      <Stack direction="row" spacing={0.75} alignItems="center">
        <FormControl size="small" sx={{ flex: 1, minWidth: 0 }}>
          <InputLabel id="ai-draw-comfy-provider-label">ComfyUI 供应商</InputLabel>
          <Select
            labelId="ai-draw-comfy-provider-label"
            label="ComfyUI 供应商"
            value={String(activeProvider?.id || '')}
            onChange={(e) => onSelectProvider(String(e.target.value || ''))}
          >
            {providers.map((p) => (
              <MenuItem key={p.id} value={p.id}>
                {p.name || 'ComfyUI 供应商'}
              </MenuItem>
            ))}
          </Select>
        </FormControl>

        <Tooltip title="连通端点并拉取实时节点说明书与模型清单">
          <span>
            <IconButton
              size="small"
              aria-label="同步 ComfyUI 节点说明书"
              disabled={!!activeObjInfoState?.loading || !activeProvider}
              onClick={onSyncObjectInfo}
            >
              <RefreshRoundedIcon fontSize="small" />
            </IconButton>
          </span>
        </Tooltip>

        <Tooltip title="管理 ComfyUI 供应商">
          <IconButton size="small" aria-label="打开 ComfyUI 供应商设置" onClick={onOpenComfySettings}>
            <SettingsRoundedIcon fontSize="small" />
          </IconButton>
        </Tooltip>
      </Stack>

      <Stack direction="row" spacing={0.75} alignItems="center" flexWrap="wrap" useFlexGap sx={{ mb: 0.25 }}>
        {activeObjInfoState?.loading ? (
          <Chip size="small" label="正在同步节点说明书与模型列表…" sx={{ bgcolor: '#f0eee6', color: 'text.secondary', fontWeight: 600 }} />
        ) : activeObjInfoState?.totalNodeTypes ? (
          <Chip
            size="small"
            label={`已同步 · ${activeObjInfoState.totalNodeTypes} 种节点${activePingState?.result?.deviceName ? ` · ${activePingState.result.deviceName}` : ''}`}
            sx={{ bgcolor: 'rgba(46, 125, 50, 0.12)', color: '#1e6b34', fontWeight: 600, maxWidth: '100%' }}
          />
        ) : activeObjInfoState?.error ? (
          <Chip
            size="small"
            label={activeObjInfoState.error}
            sx={{ bgcolor: 'rgba(211, 47, 47, 0.12)', color: '#b71c1c', fontWeight: 600, maxWidth: '100%' }}
          />
        ) : (
          <Chip size="small" label="点右侧刷新同步实时模型下拉列表" sx={{ bgcolor: '#f0eee6', color: 'text.secondary' }} />
        )}
      </Stack>

      {/* 2. 工作流模板选择 + 导入 + 参数裁剪 */}
      <Stack direction="row" spacing={0.75} alignItems="center">
        <FormControl size="small" sx={{ flex: 1, minWidth: 0 }}>
          <InputLabel id="ai-draw-comfy-wf-label">工作流模板</InputLabel>
          <Select
            labelId="ai-draw-comfy-wf-label"
            label="工作流模板"
            value={activeWorkflow?.id || ''}
            disabled={!workflows.workflows.length}
            onChange={(e) => onSelectWorkflow(String(e.target.value || ''))}
          >
            {workflows.workflows.map((w) => (
              <MenuItem key={w.id} value={w.id}>
                {w.name}
              </MenuItem>
            ))}
          </Select>
        </FormControl>

        <Tooltip title="从文件或粘贴导入 ComfyUI 工作流（API 格式 JSON）">
          <Button
            size="small"
            variant="outlined"
            startIcon={<FileUploadRoundedIcon fontSize="small" />}
            onClick={() => {
              setImportError('')
              setImportOpen(true)
            }}
            sx={{ px: 1.25, flexShrink: 0 }}
          >
            导入
          </Button>
        </Tooltip>

        <Tooltip title="裁剪本工作流要显示的可调参数与中文名称">
          <span>
            <IconButton size="small" aria-label="裁剪暴露参数" disabled={!activeWorkflow} onClick={openParamConfig}>
              <TuneRoundedIcon fontSize="small" />
            </IconButton>
          </span>
        </Tooltip>

        <Tooltip title="删除当前工作流模板">
          <span>
            <IconButton
              size="small"
              aria-label="删除工作流模板"
              disabled={!activeWorkflow}
              onClick={() => {
                if (activeWorkflow) onDeleteWorkflow(activeWorkflow.id)
              }}
            >
              <DeleteOutlineRoundedIcon fontSize="small" />
            </IconButton>
          </span>
        </Tooltip>
      </Stack>

      {/* 3. 自动生成的可调参数仪表盘（独立滚动，绝不撑开外层） */}
      <OverlayScrollArea sx={{ flex: 1, minHeight: 0 }} contentSx={{ pr: 1.25, pb: 0.75, boxSizing: 'border-box' }}>
        {!activeWorkflow ? (
          <Paper sx={{ p: 2, bgcolor: '#f0eee6', borderRadius: 2.5, textAlign: 'center' }}>
            <Stack spacing={1.25} alignItems="center">
              <Typography sx={{ fontSize: 13.5, fontWeight: 700 }}>导入 ComfyUI 工作流，自动生成参数仪表盘</Typography>
              <Typography sx={{ fontSize: 12, color: 'text.secondary', lineHeight: 1.6 }}>
                在 ComfyUI 中选择「导出 (API)」获取 JSON 文件并导入。每次生成仅在内存克隆模板并填入参数，绝不改动原工作流。
              </Typography>
              <Stack direction="row" spacing={1}>
                <Button size="small" variant="contained" startIcon={<FileUploadRoundedIcon />} onClick={() => fileInputRef.current?.click()}>
                  选择 JSON 文件
                </Button>
                <Button
                  size="small"
                  variant="outlined"
                  onClick={() => {
                    setImportError('')
                    setImportOpen(true)
                  }}
                >
                  粘贴 JSON
                </Button>
              </Stack>
            </Stack>
          </Paper>
        ) : (
          <Stack spacing={1.5}>
            <Stack direction="row" alignItems="center" justifyContent="space-between" spacing={1}>
              <Typography sx={{ fontSize: 11.5, color: 'text.secondary' }}>
                已展示 {visibleParams.length} / {activeWorkflow.params.length} 项 · 仅本次生效，不改原模板
              </Typography>
              <Tooltip title="恢复当前工作流默认参数">
                <Button size="small" variant="text" startIcon={<RestartAltRoundedIcon fontSize="small" />} onClick={onResetParamValues} sx={{ minWidth: 0, px: 0.75, fontSize: 11.5 }}>
                  重置
                </Button>
              </Tooltip>
            </Stack>

            {visibleParams.map((param) => {
              const value = param.key in activeWorkflow.values ? activeWorkflow.values[param.key] : ''
              const schema = resolveComfyFieldSchema(param, value, liveObjectInfo)

              if (schema.kind === 'select') {
                const strVal = String(value ?? '')
                const opts = schema.options.includes(strVal) || !strVal ? schema.options : [strVal, ...schema.options]
                return (
                  <FormControl key={param.key} size="small" fullWidth>
                    <InputLabel>{param.label}</InputLabel>
                    <Select label={param.label} value={strVal} onChange={(e) => onChangeParamValue(param.key, String(e.target.value))}>
                      {opts.map((opt) => (
                        <MenuItem key={opt} value={opt}>
                          {opt}
                        </MenuItem>
                      ))}
                    </Select>
                  </FormControl>
                )
              }

              if (schema.kind === 'boolean') {
                return (
                  <FormControlLabel
                    key={param.key}
                    control={<Switch size="small" checked={Boolean(value)} onChange={(e) => onChangeParamValue(param.key, e.target.checked)} />}
                    label={<Typography sx={{ fontSize: 12.5 }}>{param.label}</Typography>}
                  />
                )
              }

              if (schema.kind === 'image') {
                const staged = uploadImagesByKey[param.key]
                return (
                  <Paper key={param.key} sx={{ p: 1.25, bgcolor: '#f0eee6', borderRadius: 2 }}>
                    <Stack spacing={1}>
                      <Stack direction="row" alignItems="center" justifyContent="space-between">
                        <Typography sx={{ fontSize: 12, fontWeight: 700 }}>{param.label}</Typography>
                        <Typography sx={{ fontSize: 11, color: 'text.secondary' }}>节点 #{param.nodeId}</Typography>
                      </Stack>
                      {staged?.dataUrl ? (
                        <Stack direction="row" spacing={1} alignItems="center">
                          <Box
                            component="img"
                            src={staged.dataUrl}
                            alt={staged.name}
                            sx={{ width: 48, height: 48, borderRadius: 1.5, objectFit: 'cover', flexShrink: 0 }}
                          />
                          <Typography noWrap sx={{ fontSize: 12, flex: 1 }}>
                            {staged.name}
                          </Typography>
                          <Button size="small" color="error" variant="text" onClick={() => onClearImageInput(param.key)}>
                            清除
                          </Button>
                        </Stack>
                      ) : (
                        <Typography noWrap sx={{ fontSize: 11.5, color: 'text.secondary' }}>
                          当前使用模板默认图：{String(value || '未指定')}
                        </Typography>
                      )}
                      <Stack direction="row" spacing={0.75}>
                        <Button size="small" variant="outlined" startIcon={<ImageRoundedIcon fontSize="small" />} onClick={() => onPickImageInput(param.key)} sx={{ flex: 1 }}>
                          选本地图
                        </Button>
                        <Button
                          size="small"
                          variant="outlined"
                          startIcon={<PhotoLibraryRoundedIcon fontSize="small" />}
                          onClick={() => {
                            for (const path of refLibraryPaths.slice(0, 60)) {
                              const item = refLibraryItemsByPath[path]
                              if (!item?.dataUrl && !item?.loading && !item?.error) {
                                onEnsureRefLoaded(path)
                              }
                            }
                            setRefPickerKey(param.key)
                          }}
                          sx={{ flex: 1 }}
                        >
                          参考图库
                        </Button>
                      </Stack>
                    </Stack>
                  </Paper>
                )
              }

              if (schema.kind === 'integer' || schema.kind === 'float') {
                const numVal = Number(value)
                const safeNum = Number.isFinite(numVal) ? numVal : 0
                const showSlider =
                  !schema.isSeed &&
                  typeof schema.min === 'number' &&
                  typeof schema.max === 'number' &&
                  schema.max > schema.min &&
                  schema.max - schema.min <= 4096
                return (
                  <Box key={param.key}>
                    <Stack direction="row" spacing={0.75} alignItems="center">
                      <TextField
                        size="small"
                        fullWidth
                        type="number"
                        label={param.label}
                        value={value === '' || value === null || value === undefined ? '' : String(value)}
                        onChange={(e) => {
                          const raw = e.target.value
                          if (raw === '' || raw === '-') {
                            onChangeParamValue(param.key, raw)
                            return
                          }
                          const parsed = Number(raw)
                          onChangeParamValue(param.key, Number.isFinite(parsed) ? parsed : raw)
                        }}
                        inputProps={{
                          min: schema.isSeed ? -1 : schema.min,
                          max: schema.max,
                          step: schema.step ?? (schema.kind === 'integer' ? 1 : 0.05),
                        }}
                      />
                      {schema.isSeed ? (
                        <>
                          <Tooltip title="设为 -1（每次生成自动随机）">
                            <Button size="small" variant="outlined" onClick={() => onChangeParamValue(param.key, -1)} sx={{ minWidth: 52, px: 0.75 }}>
                              随机
                            </Button>
                          </Tooltip>
                          <Tooltip title="立刻生成一个随机种子">
                            <IconButton size="small" aria-label="生成随机种子" onClick={() => onChangeParamValue(param.key, randomComfySeed())}>
                              <CasinoRoundedIcon fontSize="small" />
                            </IconButton>
                          </Tooltip>
                        </>
                      ) : null}
                    </Stack>
                    {showSlider ? (
                      <Slider
                        size="small"
                        value={Math.min(schema.max!, Math.max(schema.min!, safeNum))}
                        min={schema.min}
                        max={schema.max}
                        step={schema.step ?? (schema.kind === 'integer' ? 1 : 0.05)}
                        onChange={(_e, next) => onChangeParamValue(param.key, Array.isArray(next) ? next[0] : next)}
                        sx={{ mt: 0.25, py: 0.5 }}
                      />
                    ) : null}
                  </Box>
                )
              }

              if (schema.kind === 'multiline') {
                return (
                  <Box key={param.key}>
                    <Stack direction="row" alignItems="center" justifyContent="space-between" sx={{ mb: 0.5 }}>
                      <Typography sx={{ fontSize: 12, fontWeight: 700, color: 'text.secondary' }}>{param.label}</Typography>
                      <Button
                        size="small"
                        variant="text"
                        startIcon={<BookmarkBorderRoundedIcon fontSize="small" />}
                        onClick={() => setPromptPickerKey(param.key)}
                        sx={{ minWidth: 0, px: 0.75, py: 0.1, fontSize: 11.5 }}
                      >
                        提示词库
                      </Button>
                    </Stack>
                    <TextField
                      fullWidth
                      size="small"
                      multiline
                      minRows={3}
                      maxRows={7}
                      value={String(value ?? '')}
                      onChange={(e) => onChangeParamValue(param.key, e.target.value)}
                    />
                  </Box>
                )
              }

              return (
                <TextField
                  key={param.key}
                  fullWidth
                  size="small"
                  label={param.label}
                  value={String(value ?? '')}
                  onChange={(e) => onChangeParamValue(param.key, e.target.value)}
                />
              )
            })}

            <FormControlLabel
              control={<Switch size="small" checked={preserveSubfolder} onChange={(e) => onChangePreserveSubfolder(e.target.checked)} />}
              label={<Typography sx={{ fontSize: 12, color: 'text.secondary' }}>保存时保留 ComfyUI 日期子文件夹层级</Typography>}
            />
          </Stack>
        )}
      </OverlayScrollArea>

      {/* 4. 错误提示 / 实时进度 / 提交生成 */}
      {error ? (
        <Alert severity="error" sx={{ py: 0.5, fontSize: 12 }}>
          {error}
        </Alert>
      ) : null}

      {liveProgress ? (
        <Paper sx={{ p: 1, bgcolor: '#f0eee6', borderRadius: 2 }}>
          <Stack spacing={0.75}>
            <Stack direction="row" alignItems="center" justifyContent="space-between" spacing={1}>
              <Typography noWrap sx={{ fontSize: 12, fontWeight: 600 }}>
                {liveProgress.message}
              </Typography>
              <Button size="small" color="error" variant="text" onClick={() => onCancelTask(liveProgress.taskId)} sx={{ minWidth: 0, px: 0.75 }}>
                中断
              </Button>
            </Stack>
            <LinearProgress
              variant={typeof liveProgress.progress === 'number' ? 'determinate' : 'indeterminate'}
              value={typeof liveProgress.progress === 'number' ? Math.round(liveProgress.progress * 100) : undefined}
              sx={{ borderRadius: 999, height: 6 }}
            />
          </Stack>
        </Paper>
      ) : null}

      <Button
        variant="contained"
        fullWidth
        disabled={submitting || !activeWorkflow || !activeProvider}
        onClick={onGenerate}
        sx={{ py: 1, fontWeight: 700 }}
      >
        {submitting ? '正在提交至 ComfyUI…' : '生成（ComfyUI）'}
      </Button>

      {/* 导入工作流弹窗（支持选文件或直接粘贴） */}
      <Dialog open={importOpen} onClose={() => setImportOpen(false)} maxWidth="sm" fullWidth>
        <DialogTitle>导入 ComfyUI 工作流（API 格式）</DialogTitle>
        <DialogContent>
          <Stack spacing={1.5} sx={{ mt: 0.5 }}>
            {importError ? <Alert severity="error">{importError}</Alert> : null}
            <Stack direction="row" spacing={1} alignItems="center">
              <Button
                size="small"
                variant="outlined"
                startIcon={<FileUploadRoundedIcon fontSize="small" />}
                onClick={() => {
                  setImportOpen(false)
                  fileInputRef.current?.click()
                }}
              >
                选择本地 JSON 文件
              </Button>
              <Typography sx={{ fontSize: 12, color: 'text.secondary' }}>
                或直接在下方粘贴 ComfyUI 导出的 API JSON
              </Typography>
            </Stack>
            <TextField
              size="small"
              fullWidth
              label="工作流名称"
              value={importName}
              onChange={(e) => setImportName(e.target.value)}
              placeholder="例如：SDXL 文生图 / Flux 精修"
            />
            <TextField
              size="small"
              fullWidth
              multiline
              minRows={8}
              maxRows={14}
              label="粘贴 ComfyUI API 格式 JSON"
              value={importJson}
              onChange={(e) => setImportJson(e.target.value)}
              placeholder='{"3": {"class_type": "KSampler", "inputs": {...}}}'
            />
          </Stack>
        </DialogContent>
        <DialogActions>
          <Button onClick={() => setImportOpen(false)}>取消</Button>
          <Button variant="contained" disabled={!importJson.trim()} onClick={handleConfirmPasteImport}>
            解析并导入
          </Button>
        </DialogActions>
      </Dialog>

      {/* 裁剪暴露参数弹窗 */}
      <Dialog open={configOpen} onClose={() => setConfigOpen(false)} maxWidth="md" fullWidth>
        <DialogTitle>裁剪仪表盘可调参数（{activeWorkflow?.name || ''}）</DialogTitle>
        <DialogContent sx={{ height: 480, display: 'flex', flexDirection: 'column', gap: 1.25 }}>
          <Stack direction="row" spacing={1} alignItems="center" sx={{ mt: 0.5 }}>
            <TextField
              size="small"
              fullWidth
              placeholder="搜索节点名、参数名或别名…"
              value={configQuery}
              onChange={(e) => setConfigQuery(e.target.value)}
            />
            <Button
              size="small"
              variant="outlined"
              onClick={() => setConfigDraft((list) => list.map((p) => ({ ...p, visible: isCommonComfyParam(p.nodeType, p.inputName) })))}
              sx={{ flexShrink: 0 }}
            >
              仅常用项
            </Button>
            <Button
              size="small"
              variant="outlined"
              onClick={() => setConfigDraft((list) => list.map((p) => ({ ...p, visible: true })))}
              sx={{ flexShrink: 0 }}
            >
              全选
            </Button>
          </Stack>

          <OverlayScrollArea sx={{ flex: 1, minHeight: 0 }} contentSx={{ pr: 1.25 }}>
            <Stack spacing={0.75}>
              {filteredConfigDraft.map((item) => (
                <Paper key={item.key} sx={{ p: 1, bgcolor: '#f0eee6', borderRadius: 2 }}>
                  <Stack direction="row" spacing={1} alignItems="center">
                    <Checkbox
                      size="small"
                      checked={item.visible}
                      onChange={(e) => {
                        const checked = e.target.checked
                        setConfigDraft((list) => list.map((x) => (x.key === item.key ? { ...x, visible: checked } : x)))
                      }}
                    />
                    <Box sx={{ width: 210, minWidth: 160 }}>
                      <Typography noWrap sx={{ fontSize: 12.5, fontWeight: 700 }}>
                        #{item.nodeId} {item.nodeTitle}
                      </Typography>
                      <Typography noWrap sx={{ fontSize: 11, color: 'text.secondary' }}>
                        {item.nodeType} · {item.inputName}
                      </Typography>
                    </Box>
                    <TextField
                      size="small"
                      fullWidth
                      label="仪表盘显示名称"
                      value={item.label}
                      onChange={(e) => {
                        const label = e.target.value
                        setConfigDraft((list) => list.map((x) => (x.key === item.key ? { ...x, label } : x)))
                      }}
                    />
                  </Stack>
                </Paper>
              ))}
            </Stack>
          </OverlayScrollArea>
        </DialogContent>
        <DialogActions>
          <Button onClick={() => setConfigOpen(false)}>取消</Button>
          <Button
            variant="contained"
            onClick={() => {
              if (activeWorkflow) onUpdateParams(activeWorkflow.id, configDraft)
              setConfigOpen(false)
            }}
          >
            保存参数配置
          </Button>
        </DialogActions>
      </Dialog>

      {/* 从提示词收藏夹插入弹窗 */}
      <Dialog open={!!promptPickerKey} onClose={() => setPromptPickerKey('')} maxWidth="sm" fullWidth>
        <DialogTitle>从提示词收藏夹插入</DialogTitle>
        <DialogContent sx={{ height: 380, display: 'flex', flexDirection: 'column' }}>
          <OverlayScrollArea sx={{ flex: 1, minHeight: 0 }} contentSx={{ pr: 1 }}>
            {!allPrompts.length ? (
              <Typography sx={{ fontSize: 13, color: 'text.secondary', py: 2 }}>
                提示词收藏夹暂无内容，可先在普通模式下收藏常用提示词。
              </Typography>
            ) : (
              <Stack spacing={0.75}>
                {allPrompts.map((p) => (
                  <Paper
                    key={p.id}
                    onClick={() => {
                      onChangeParamValue(promptPickerKey, p.text)
                      setPromptPickerKey('')
                    }}
                    sx={{ p: 1.25, bgcolor: '#f0eee6', borderRadius: 2, cursor: 'pointer', '&:hover': { bgcolor: '#e8e6dc' } }}
                  >
                    <Typography sx={{ fontSize: 11, color: 'text.secondary', mb: 0.25 }}>{p.folderName}</Typography>
                    <Typography sx={{ fontSize: 12.5, display: '-webkit-box', WebkitLineClamp: 3, WebkitBoxOrient: 'vertical', overflow: 'hidden' }}>
                      {p.text}
                    </Typography>
                  </Paper>
                ))}
              </Stack>
            )}
          </OverlayScrollArea>
        </DialogContent>
        <DialogActions>
          <Button onClick={() => setPromptPickerKey('')}>关闭</Button>
        </DialogActions>
      </Dialog>

      {/* 从参考图库选择输入图弹窗 */}
      <Dialog open={!!refPickerKey} onClose={() => setRefPickerKey('')} maxWidth="sm" fullWidth>
        <DialogTitle>从参考图库选择输入图片</DialogTitle>
        <DialogContent sx={{ height: 380, display: 'flex', flexDirection: 'column' }}>
          <OverlayScrollArea sx={{ flex: 1, minHeight: 0 }} contentSx={{ pr: 1 }}>
            {!refLibraryPaths.length ? (
              <Typography sx={{ fontSize: 13, color: 'text.secondary', py: 2 }}>
                参考图库为空，可直接点「选本地图」上传图片。
              </Typography>
            ) : (
              <Box sx={{ display: 'grid', gridTemplateColumns: 'repeat(auto-fill, minmax(112px, 1fr))', gap: 1 }}>
                {refLibraryPaths.slice(0, 60).map((path) => {
                  const item = refLibraryItemsByPath[path]
                  return (
                    <Paper
                      key={path}
                      onClick={() => {
                        onPickImageFromRefLibrary(refPickerKey, path)
                        setRefPickerKey('')
                      }}
                      sx={{ p: 0.75, bgcolor: '#f0eee6', borderRadius: 2, cursor: 'pointer', '&:hover': { bgcolor: '#e8e6dc' } }}
                    >
                      <Box sx={{ width: '100%', aspectRatio: '1 / 1', borderRadius: 1.5, overflow: 'hidden', bgcolor: '#e8e6dc', mb: 0.5 }}>
                        {item?.dataUrl ? (
                          <Box component="img" src={item.dataUrl} alt={path} sx={{ width: '100%', height: '100%', objectFit: 'cover' }} />
                        ) : null}
                      </Box>
                      <Typography noWrap sx={{ fontSize: 11 }}>
                        {path.split(/[\\/]/).pop()}
                      </Typography>
                    </Paper>
                  )
                })}
              </Box>
            )}
          </OverlayScrollArea>
        </DialogContent>
        <DialogActions>
          <Button onClick={() => setRefPickerKey('')}>关闭</Button>
        </DialogActions>
      </Dialog>
    </Box>
  )
}
