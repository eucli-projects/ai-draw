import * as React from 'react'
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
  IconButton,
  Paper,
  Popover,
  Stack,
  TextField,
  Typography,
} from '@mui/material'
import CloseRoundedIcon from '@mui/icons-material/CloseRounded'
import DeleteRoundedIcon from '@mui/icons-material/DeleteRounded'
import SaveRoundedIcon from '@mui/icons-material/SaveRounded'
import type { AiDrawGateway } from '../../gateway/types'
import type { AiDrawController, AiDrawControllerState, AiDrawImageHistoryItem } from '../../controller/createController'
import { OverlayScrollArea } from '../components/OverlayScrollArea'

export type OutputGalleryDialogProps = {
  gateway: AiDrawGateway
  controller: AiDrawController
  state: AiDrawControllerState
  autoSave: boolean
  deleteConfirmOpen: boolean
  onDeleteConfirmOpenChange: (open: boolean) => void
  imageDetailAnchorEl: HTMLElement | null
  onCloseImageDetailPopover: () => void
  open: boolean
  onClose: () => void
  query: string
  onQueryChange: (q: string) => void
  multiMode: boolean
  onMultiModeChange: React.Dispatch<React.SetStateAction<boolean>>
  selectedSet: Set<string>
  selectedCount: number
  onToggleSelected: (savedPath: string) => void
  onClearSelection: () => void
  exporting: boolean
  onExportingChange: (v: boolean) => void
  deleteBatchConfirm: { open: boolean; paths: string[] }
  onDeleteBatchConfirmChange: React.Dispatch<React.SetStateAction<{ open: boolean; paths: string[] }>>
  filteredItems: AiDrawImageHistoryItem[]
  limit: number
  shownCount: number
  scrollRef: React.RefObject<HTMLDivElement>
  sentinelRef: React.RefObject<HTMLDivElement>
  onOpenLightbox: (savedPath: string) => void
}

export function OutputGalleryDialog(props: OutputGalleryDialogProps) {
  const {
    gateway,
    controller,
    state,
    autoSave,
    deleteConfirmOpen,
    onDeleteConfirmOpenChange,
    imageDetailAnchorEl,
    onCloseImageDetailPopover,
    open,
    onClose,
    query,
    onQueryChange,
    multiMode,
    onMultiModeChange,
    selectedSet,
    selectedCount,
    onToggleSelected,
    onClearSelection,
    exporting,
    onExportingChange,
    deleteBatchConfirm,
    onDeleteBatchConfirmChange,
    filteredItems,
    limit,
    shownCount,
    scrollRef,
    sentinelRef,
    onOpenLightbox,
  } = props
  const { host, clipboard } = gateway

  const handleCloseGallery = () => {
    onClose()
    onMultiModeChange(false)
    onClearSelection()
  }

  return (
    <>
      <Dialog open={deleteConfirmOpen} onClose={() => onDeleteConfirmOpenChange(false)} fullWidth maxWidth="xs">
        <DialogTitle>确认删除？</DialogTitle>
        <DialogContent>
          <Typography sx={{ fontSize: 13, color: 'text.secondary' }}>
            将从输出目录删除当前图片文件，此操作不可撤销。
          </Typography>
          {state.savedPath ? (
            <Typography sx={{ mt: 1, fontSize: 12, wordBreak: 'break-all' }}>{state.savedPath}</Typography>
          ) : null}
        </DialogContent>
        <DialogActions>
          <Button onClick={() => onDeleteConfirmOpenChange(false)}>取消</Button>
          <Button
            color="error"
            variant="contained"
            onClick={() => {
              onDeleteConfirmOpenChange(false)
              void controller.deleteCurrentOutputImage()
            }}
            disabled={!state.savedPath}
          >
            删除
          </Button>
        </DialogActions>
      </Dialog>

      <Popover
        open={!!imageDetailAnchorEl}
        anchorEl={imageDetailAnchorEl}
        onClose={onCloseImageDetailPopover}
        anchorOrigin={{ vertical: 'bottom', horizontal: 'right' }}
        transformOrigin={{ vertical: 'top', horizontal: 'right' }}
        PaperProps={{ sx: { width: 520, maxWidth: 'calc(100vw - 24px)', borderRadius: 3 } }}
      >
        <Box sx={{ p: 1.5, display: 'flex', alignItems: 'center', gap: 1 }}>
          <Typography sx={{ fontWeight: 800, fontSize: 13 }}>详情</Typography>
          <Box sx={{ flex: 1 }} />
          <Button size="small" variant="outlined" onClick={onCloseImageDetailPopover}>
            关闭
          </Button>
        </Box>
        <Box sx={{ p: 1.5, display: 'flex', flexDirection: 'column', gap: 1.25 }}>
          {state.savedPath ? (
            <Alert
              severity="success"
              variant="outlined"
              action={
                <Button
                  size="small"
                  onClick={() => {
                    void clipboard
                      .writeText(state.savedPath)
                      .then(() => host.toast('已复制保存路径'))
                      .catch((e: any) => host.toast(`复制失败：${String(e?.message || e)}`))
                  }}
                >
                  复制路径
                </Button>
              }
            >
              已保存：{state.savedPath}
            </Alert>
          ) : autoSave && state.imageDataUrl ? (
            <Alert severity="info" variant="outlined">
              自动保存已开启：后台保存完成后会自动更新“已保存路径”。
            </Alert>
          ) : (
            <Alert severity="warning" variant="outlined">
              暂无保存信息。
            </Alert>
          )}

          <Paper variant="outlined" sx={{ p: 1.25 }}>
            <Stack direction="row" spacing={1} alignItems="center">
              <Typography sx={{ fontSize: 12, color: 'text.secondary' }}>输出目录</Typography>
              <Box sx={{ flex: 1 }} />
              <Button size="small" variant="outlined" onClick={() => void controller.openOutputDir()}>
                打开
              </Button>
              <Button
                size="small"
                variant="outlined"
                onClick={() => {
                  const text = String(state.outputDir || '').trim()
                  if (!text) return host.toast('输出目录为空')
                  void clipboard
                    .writeText(text)
                    .then(() => host.toast('已复制输出目录'))
                    .catch((e: any) => host.toast(`复制失败：${String(e?.message || e)}`))
                }}
              >
                复制
              </Button>
            </Stack>
            <Typography sx={{ mt: 0.75, fontSize: 12, color: 'text.primary', wordBreak: 'break-all' }}>
              {state.outputDir || '未设置'}
            </Typography>
          </Paper>
        </Box>
      </Popover>

      <Dialog
        open={open}
        onClose={handleCloseGallery}
        maxWidth={false}
        PaperProps={{
          sx: {
            width: 980,
            maxWidth: 'calc(100vw - 24px)',
            height: 'min(860px, calc(100vh - 24px))',
            borderRadius: 3,
            overflow: 'hidden',
          },
        }}
      >
        <DialogContent sx={{ p: 0, height: '100%' }}>
          <Box sx={{ position: 'relative', height: '100%', p: 2, pt: 5 }}>
            <IconButton
              size="small"
              onClick={handleCloseGallery}
              aria-label="关闭图片批量预览"
              sx={{ position: 'absolute', right: 8, top: 8, bgcolor: 'rgba(250,249,245,0.92)' }}
            >
              <CloseRoundedIcon fontSize="small" />
            </IconButton>

            <Stack spacing={1.25} sx={{ height: '100%' }}>
              <Stack direction="row" spacing={1} alignItems="center">
                <TextField
                  size="small"
                  value={query}
                  onChange={(e) => onQueryChange(e.target.value)}
                  placeholder="按文件名搜索（savedPath）"
                  fullWidth
                />
                <Button
                  size="small"
                  variant={multiMode ? 'contained' : 'outlined'}
                  onClick={() => {
                    onMultiModeChange((m) => {
                      const next = !m
                      if (!next) onClearSelection()
                      return next
                    })
                  }}
                >
                  {multiMode ? '完成' : '多选'}
                </Button>
                {multiMode ? (
                  <>
                    <Button
                      size="small"
                      variant="outlined"
                      startIcon={<SaveRoundedIcon fontSize="small" />}
                      disabled={!selectedCount || exporting}
                      onClick={() => {
                        const paths = Array.from(selectedSet)
                        if (!paths.length) return
                        onExportingChange(true)
                        void controller
                          .exportOutputImages(paths)
                          .then(
                            () => onClearSelection(),
                            () => {},
                          )
                          .finally(() => onExportingChange(false))
                      }}
                    >
                      {exporting ? '导出中…' : '导出'}
                    </Button>
                    <Button
                      size="small"
                      variant="outlined"
                      color="error"
                      startIcon={<DeleteRoundedIcon fontSize="small" />}
                      disabled={!selectedCount || exporting}
                      onClick={() => {
                        const paths = Array.from(selectedSet)
                        if (!paths.length) return
                        onDeleteBatchConfirmChange({ open: true, paths })
                      }}
                    >
                      删除
                    </Button>
                    <Chip size="small" variant="outlined" color="primary" label={`已选 ${selectedCount} 张`} />
                  </>
                ) : null}
                <Button size="small" variant="contained" onClick={() => void controller.refreshImageHistory()}>
                  刷新
                </Button>
                <Chip size="small" variant="outlined" label={`${shownCount}/${filteredItems.length}`} />
              </Stack>

              <OverlayScrollArea sx={{ flex: 1, minHeight: 0 }} scrollRef={scrollRef}>
                <Box
                  sx={{
                    display: 'grid',
                    gridTemplateColumns: 'repeat(auto-fill, minmax(160px, 1fr))',
                    gap: 1,
                    pr: 0.5,
                  }}
                >
                  {filteredItems.length ? (
                    filteredItems.slice(0, limit).map((it, idx) => {
                      const savedPath = String(it?.savedPath || '').trim()
                      const dataUrl = String(it?.dataUrl || '').trim()
                      const loading = !!it?.loading
                      const error = String(it?.error || '').trim()
                      const key = savedPath || `idx:${idx}`
                      const name = savedPath.split(/[\\/]/).pop() || savedPath || '输出图片'
                      const selected = multiMode && selectedSet.has(savedPath)
                      return (
                        <Box
                          key={key}
                          sx={{
                            borderRadius: 2,
                            bgcolor: 'rgba(255,255,255,0.78)',
                            p: 1,
                            cursor: 'pointer',
                            overflow: 'hidden',
                            ...(selected ? { border: '1px solid', borderColor: 'primary.main' } : null),
                          }}
                          data-saved-path={savedPath}
                          onMouseEnter={() => controller.ensureImageHistoryItemLoaded(savedPath)}
                          onFocus={() => controller.ensureImageHistoryItemLoaded(savedPath)}
                          tabIndex={0}
                          onClick={(e) => {
                            if (e.ctrlKey && savedPath) {
                              e.preventDefault()
                              e.stopPropagation()
                              onOpenLightbox(savedPath)
                              return
                            }
                            if (multiMode) return onToggleSelected(savedPath)
                            const realIndex = state.imageHistory.findIndex((x) => String(x?.savedPath || '').trim() === savedPath)
                            if (realIndex >= 0) {
                              void controller.refreshImageHistory(savedPath).catch(() => {})
                            }
                            handleCloseGallery()
                          }}
                          onKeyDown={(e) => {
                            if (e.key !== 'Enter' && e.key !== ' ') return
                            e.preventDefault()
                            if (multiMode) return onToggleSelected(savedPath)
                            const realIndex = state.imageHistory.findIndex((x) => String(x?.savedPath || '').trim() === savedPath)
                            if (realIndex >= 0) {
                              void controller.refreshImageHistory(savedPath).catch(() => {})
                            }
                            handleCloseGallery()
                          }}
                        >
                          <Box
                            sx={{
                              position: 'relative',
                              height: 120,
                              borderRadius: 2,
                              bgcolor: '#fff',
                              display: 'flex',
                              alignItems: 'center',
                              justifyContent: 'center',
                              overflow: 'hidden',
                            }}
                          >
                            {multiMode ? (
                              <Checkbox
                                size="small"
                                checked={selectedSet.has(savedPath)}
                                onClick={(e) => {
                                  e.preventDefault()
                                  e.stopPropagation()
                                }}
                                onChange={() => onToggleSelected(savedPath)}
                                inputProps={{ 'aria-label': `选择 ${name}` }}
                                sx={{ position: 'absolute', left: 4, top: 4, zIndex: 1, bgcolor: 'rgba(250,249,245,0.92)' }}
                              />
                            ) : null}
                            {dataUrl ? (
                              <Box
                                component="img"
                                src={dataUrl}
                                alt="输出缩略图"
                                loading="lazy"
                                decoding="async"
                                sx={{ width: '100%', height: '100%', objectFit: 'cover' }}
                              />
                            ) : error ? (
                              <Typography sx={{ fontSize: 12, color: 'error.main' }}>加载失败</Typography>
                            ) : loading ? (
                              <Typography sx={{ fontSize: 12, color: 'text.secondary' }}>加载中…</Typography>
                            ) : (
                              <Typography sx={{ fontSize: 12, color: 'text.secondary' }}>未加载</Typography>
                            )}
                          </Box>
                          <Typography sx={{ mt: 0.75, fontSize: 11, color: 'text.secondary', wordBreak: 'break-all' }}>
                            {savedPath || '未知路径'}
                          </Typography>
                        </Box>
                      )
                    })
                  ) : (
                    <Typography sx={{ fontSize: 13, color: 'text.secondary' }}>暂无输出图片</Typography>
                  )}
                </Box>

                {filteredItems.length > limit ? (
                  <Box ref={sentinelRef} aria-hidden sx={{ height: 1, width: '100%' }} />
                ) : null}
              </OverlayScrollArea>
            </Stack>
          </Box>
        </DialogContent>
      </Dialog>

      <Dialog
        open={deleteBatchConfirm.open}
        onClose={() => onDeleteBatchConfirmChange({ open: false, paths: [] })}
        fullWidth
        maxWidth="xs"
      >
        <DialogTitle>确认删除？</DialogTitle>
        <DialogContent>
          <Typography sx={{ fontSize: 13, color: 'text.secondary' }}>
            将删除 {deleteBatchConfirm.paths.length} 张输出图片，此操作不可撤销。
          </Typography>
        </DialogContent>
        <DialogActions>
          <Button onClick={() => onDeleteBatchConfirmChange({ open: false, paths: [] })}>取消</Button>
          <Button
            color="error"
            variant="contained"
            disabled={!deleteBatchConfirm.paths.length}
            onClick={() => {
              const paths = deleteBatchConfirm.paths.slice()
              onDeleteBatchConfirmChange({ open: false, paths: [] })
              if (!paths.length) return
              void controller.deleteOutputImages(paths).then(
                () => {
                  onClearSelection()
                },
                (e: any) => host.toast(`删除失败：${String(e?.message || e)}`),
              )
            }}
          >
            删除
          </Button>
        </DialogActions>
      </Dialog>
    </>
  )
}
