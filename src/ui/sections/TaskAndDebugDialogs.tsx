import {
  Alert,
  Box,
  Button,
  Chip,
  Dialog,
  DialogActions,
  DialogContent,
  DialogTitle,
  IconButton,
  Menu,
  MenuItem,
  Paper,
  Popover,
  Stack,
  TextField,
  Typography,
} from '@mui/material'
import CloseRoundedIcon from '@mui/icons-material/CloseRounded'
import ContentCopyRoundedIcon from '@mui/icons-material/ContentCopyRounded'
import MoreHorizRoundedIcon from '@mui/icons-material/MoreHorizRounded'
import type { AiDrawGateway } from '../../gateway/types'
import type { AiDrawController, AiDrawControllerState } from '../../controller/createController'
import { OverlayScrollArea } from '../components/OverlayScrollArea'
import { formatDateTime, taskHistoryStatusLabel } from './AppHelpers'

export type TaskAndDebugDialogsProps = {
  gateway: AiDrawGateway
  controller: AiDrawController
  state: AiDrawControllerState
  taskAnchorEl: HTMLElement | null
  onCloseTaskPopover: () => void
  taskHistoryOpen: boolean
  onTaskHistoryOpenChange: (open: boolean) => void
  taskHistoryMenuAnchorEl: HTMLElement | null
  onTaskHistoryMenuAnchorChange: (el: HTMLElement | null) => void
  taskHistoryClearConfirmOpen: boolean
  onTaskHistoryClearConfirmOpenChange: (open: boolean) => void
  debugDialogOpen: boolean
  onDebugDialogOpenChange: (open: boolean) => void
}

export function TaskAndDebugDialogs(props: TaskAndDebugDialogsProps) {
  const {
    gateway,
    controller,
    state,
    taskAnchorEl,
    onCloseTaskPopover,
    taskHistoryOpen,
    onTaskHistoryOpenChange,
    taskHistoryMenuAnchorEl,
    onTaskHistoryMenuAnchorChange,
    taskHistoryClearConfirmOpen,
    onTaskHistoryClearConfirmOpenChange,
    debugDialogOpen,
    onDebugDialogOpenChange,
  } = props
  const { host, clipboard } = gateway

  return (
    <>
      <Popover
        open={!!taskAnchorEl}
        anchorEl={taskAnchorEl}
        onClose={onCloseTaskPopover}
        anchorOrigin={{ vertical: 'bottom', horizontal: 'right' }}
        transformOrigin={{ vertical: 'top', horizontal: 'right' }}
        PaperProps={{ sx: { width: 480, maxWidth: 'calc(100vw - 24px)', borderRadius: 3 } }}
      >
        <Box sx={{ p: 1.5, display: 'flex', alignItems: 'center', gap: 1 }}>
          <Typography sx={{ fontWeight: 800, fontSize: 13 }}>任务</Typography>
          <Chip size="small" variant="outlined" label={String(state.tasks.length)} />
          <Box sx={{ flex: 1 }} />
          <Button
            size="small"
            variant="outlined"
            onClick={() => onTaskHistoryOpenChange(true)}
            disabled={!state.taskHistory.length}
          >
            任务历史
          </Button>
          <Button
            size="small"
            variant="outlined"
            color="error"
            disabled={!state.tasks.length}
            onClick={() => void controller.cancelAllTasks()}
          >
            取消全部
          </Button>
          <Button size="small" variant="outlined" onClick={onCloseTaskPopover}>
            关闭
          </Button>
        </Box>
        <Box sx={{ maxHeight: 520, overflow: 'hidden' }}>
          <OverlayScrollArea fill={false} contentSx={{ maxHeight: 520, p: 1.5 }}>
            {!state.tasks.length ? (
              <Typography sx={{ fontSize: 13, color: 'text.secondary' }}>暂无任务。</Typography>
            ) : (
              <Stack spacing={1}>
                {state.tasks.map((t) => (
                  <Paper key={t.id} variant="outlined" sx={{ p: 1 }}>
                    <Stack direction="row" spacing={1} alignItems="center">
                      <Typography sx={{ fontSize: 12, color: 'text.secondary', flex: 1, minWidth: 0 }} noWrap title={t.id}>
                        {t.id}
                      </Typography>
                      <Chip size="small" variant="outlined" label={t.status} />
                      <Button size="small" variant="text" color="error" onClick={() => void controller.cancelTask(t.id)}>
                        取消
                      </Button>
                    </Stack>
                    {t.prompt ? (
                      <Typography sx={{ mt: 0.75, fontSize: 12, color: 'text.primary', whiteSpace: 'pre-wrap' }}>
                        {t.prompt}
                      </Typography>
                    ) : null}
                  </Paper>
                ))}
              </Stack>
            )}
          </OverlayScrollArea>
        </Box>
      </Popover>

      <Dialog
        open={taskHistoryOpen}
        onClose={() => onTaskHistoryOpenChange(false)}
        maxWidth={false}
        PaperProps={{
          sx: {
            width: 920,
            maxWidth: 'calc(100vw - 24px)',
            height: 'min(820px, calc(100vh - 24px))',
            borderRadius: 3,
            overflow: 'hidden',
          },
        }}
      >
        <DialogContent sx={{ p: 0, height: '100%' }}>
          <Box sx={{ position: 'relative', height: '100%', p: 2, pt: 5 }}>
            <IconButton
              size="small"
              onClick={() => onTaskHistoryOpenChange(false)}
              aria-label="关闭任务历史"
              sx={{ position: 'absolute', right: 8, top: 8, bgcolor: 'rgba(250,249,245,0.92)' }}
            >
              <CloseRoundedIcon fontSize="small" />
            </IconButton>

            <Stack spacing={1.25} sx={{ height: '100%' }}>
              <Stack direction="row" spacing={1} alignItems="center">
                <Typography sx={{ fontSize: 16, fontWeight: 700 }}>任务历史记录</Typography>
                <Chip size="small" variant="outlined" label={`${state.taskHistory.length} 条`} />
                <Box sx={{ flex: 1 }} />
                <IconButton
                  size="small"
                  aria-label="任务历史更多操作"
                  onClick={(e) => onTaskHistoryMenuAnchorChange(e.currentTarget)}
                  disabled={!state.taskHistory.length}
                >
                  <MoreHorizRoundedIcon fontSize="small" />
                </IconButton>
              </Stack>

              <OverlayScrollArea sx={{ flex: 1, minHeight: 0 }}>
                <Stack spacing={1} sx={{ pr: 0.5 }}>
                  {!state.taskHistory.length ? (
                    <Paper variant="outlined" sx={{ p: 2, borderRadius: 2 }}>
                      <Typography sx={{ fontSize: 13, color: 'text.secondary' }}>暂无任务历史记录。</Typography>
                    </Paper>
                  ) : (
                    state.taskHistory.map((item) => {
                      const statusLabel = taskHistoryStatusLabel(item)
                      const failureReason = String(item.failureReason || '').trim()
                      return (
                        <Paper key={item.id} variant="outlined" sx={{ p: 1.25, borderRadius: 2 }}>
                          <Stack spacing={0.9}>
                            <Stack direction="row" spacing={1} alignItems="center">
                              <Chip
                                size="small"
                                color={item.success === true ? 'success' : item.status === 'failed' ? 'error' : 'default'}
                                variant={item.success === true ? 'filled' : 'outlined'}
                                label={statusLabel}
                              />
                              <Chip
                                size="small"
                                variant="outlined"
                                label={item.mode === 'comfyui' ? 'ComfyUI' : item.mode === 'local-edit' ? '局部修改' : '普通生成'}
                              />
                              <Typography sx={{ fontSize: 12, color: 'text.secondary' }}>
                                请求时间：{formatDateTime(item.requestAt)}
                              </Typography>
                              <Box sx={{ flex: 1 }} />
                              <Typography sx={{ fontSize: 12, color: 'text.secondary' }}>
                                更新时间：{formatDateTime(item.updatedAt)}
                              </Typography>
                            </Stack>

                            <Stack direction="row" spacing={2} useFlexGap flexWrap="wrap">
                              <Typography sx={{ fontSize: 12, color: 'text.secondary' }}>
                                供应商：<Box component="span" sx={{ color: 'text.primary' }}>{item.providerName || item.providerId || '-'}</Box>
                              </Typography>
                              <Typography sx={{ fontSize: 12, color: 'text.secondary' }}>
                                模型：<Box component="span" sx={{ color: 'text.primary' }}>{item.model || '-'}</Box>
                              </Typography>
                              <Typography sx={{ fontSize: 12, color: 'text.secondary' }}>
                                任务 ID：<Box component="span" sx={{ color: 'text.primary', wordBreak: 'break-all' }}>{item.taskId || '-'}</Box>
                              </Typography>
                            </Stack>

                            <Paper variant="outlined" sx={{ p: 1, bgcolor: 'rgba(255,255,255,0.72)' }}>
                              <Typography sx={{ fontSize: 12, color: 'text.secondary', mb: 0.5 }}>提示词</Typography>
                              <Typography sx={{ fontSize: 13, whiteSpace: 'pre-wrap', wordBreak: 'break-word' }}>
                                {item.prompt || '-'}
                              </Typography>
                            </Paper>

                            {failureReason ? (
                              <Alert severity="error" variant="outlined">
                                失败原因：{failureReason}
                              </Alert>
                            ) : null}
                          </Stack>
                        </Paper>
                      )
                    })
                  )}
                </Stack>
              </OverlayScrollArea>
            </Stack>
          </Box>
        </DialogContent>
      </Dialog>

      <Menu
        open={!!taskHistoryMenuAnchorEl}
        anchorEl={taskHistoryMenuAnchorEl}
        onClose={() => onTaskHistoryMenuAnchorChange(null)}
        anchorOrigin={{ vertical: 'bottom', horizontal: 'right' }}
        transformOrigin={{ vertical: 'top', horizontal: 'right' }}
      >
        <MenuItem
          onClick={() => {
            onTaskHistoryMenuAnchorChange(null)
            onTaskHistoryClearConfirmOpenChange(true)
          }}
        >
          清空记录
        </MenuItem>
      </Menu>

      <Dialog
        open={taskHistoryClearConfirmOpen}
        onClose={() => onTaskHistoryClearConfirmOpenChange(false)}
        fullWidth
        maxWidth="xs"
      >
        <DialogTitle>确认清空任务历史</DialogTitle>
        <DialogContent>
          <Typography sx={{ fontSize: 13, color: 'text.secondary' }}>
            清空后将删除全部任务历史记录，且无法恢复。确认继续吗？
          </Typography>
        </DialogContent>
        <DialogActions>
          <Button onClick={() => onTaskHistoryClearConfirmOpenChange(false)}>取消</Button>
          <Button
            color="error"
            variant="contained"
            onClick={() => {
              onTaskHistoryClearConfirmOpenChange(false)
              void controller.clearTaskHistory()
            }}
          >
            确认清空
          </Button>
        </DialogActions>
      </Dialog>

      <Dialog open={debugDialogOpen} onClose={() => onDebugDialogOpenChange(false)} fullWidth maxWidth="md">
        <DialogTitle>调试信息</DialogTitle>
        <DialogContent dividers>
          {state.lastDebugRecord ? (
            <Stack spacing={2} sx={{ pt: 0.5 }}>
              <Stack direction="row" spacing={1} alignItems="center" flexWrap="wrap">
                <Chip
                  size="small"
                  label={`模式：${state.lastDebugRecord.mode === 'comfyui' ? 'ComfyUI' : state.lastDebugRecord.mode === 'local-edit' ? '局部' : '普通'}`}
                />
                <Chip
                  size="small"
                  color={state.lastDebugRecord.status === 'failed' ? 'error' : state.lastDebugRecord.status === 'succeeded' ? 'success' : 'default'}
                  label={`状态：${state.lastDebugRecord.status}`}
                />
                <Chip size="small" variant="outlined" label={`尝试 ${Math.max(1, Number(state.lastDebugRecord.attemptCount || 0))} 次`} />
                {state.lastDebugRecord.response.status != null ? (
                  <Chip size="small" variant="outlined" label={`HTTP ${state.lastDebugRecord.response.status}`} />
                ) : null}
              </Stack>

              <TextField size="small" label="请求 URL" value={state.lastDebugRecord.request.url} fullWidth InputProps={{ readOnly: true }} />
              <TextField size="small" label="请求方法" value={state.lastDebugRecord.request.method} fullWidth InputProps={{ readOnly: true }} />
              <TextField
                size="small"
                label="请求头"
                value={JSON.stringify(state.lastDebugRecord.request.headers || {}, null, 2)}
                fullWidth
                multiline
                minRows={4}
                InputProps={{ readOnly: true }}
              />
              <TextField
                size="small"
                label="请求体"
                value={state.lastDebugRecord.request.bodyText || ''}
                fullWidth
                multiline
                minRows={8}
                maxRows={18}
                InputProps={{ readOnly: true }}
              />
              <TextField
                size="small"
                label="响应体"
                value={state.lastDebugRecord.response.bodyText || state.lastDebugRecord.response.errorText || ''}
                fullWidth
                multiline
                minRows={8}
                maxRows={18}
                InputProps={{ readOnly: true }}
              />
            </Stack>
          ) : (
            <Typography sx={{ fontSize: 13, color: 'text.secondary' }}>
              暂无调试记录。开启调试模式后，发起一次生成请求即可在这里查看本次实际请求与响应。
            </Typography>
          )}
        </DialogContent>
        <DialogActions>
          <Button
            onClick={() => {
              const record = state.lastDebugRecord
              if (!record) return
              const text = JSON.stringify(record, null, 2)
              void clipboard.writeText(text).then(() => host.toast('调试信息已复制')).catch(() => host.toast('复制失败'))
            }}
            disabled={!state.lastDebugRecord}
            startIcon={<ContentCopyRoundedIcon />}
          >
            复制
          </Button>
          <Button onClick={() => onDebugDialogOpenChange(false)}>关闭</Button>
        </DialogActions>
      </Dialog>
    </>
  )
}
