import * as React from 'react'
import {
  Box,
  Button,
  Checkbox,
  Chip,
  Dialog,
  DialogActions,
  DialogContent,
  DialogTitle,
  IconButton,
  Menu,
  MenuItem,
  Paper,
  Stack,
  TextField,
  Typography,
} from '@mui/material'
import AddRoundedIcon from '@mui/icons-material/AddRounded'
import CloseRoundedIcon from '@mui/icons-material/CloseRounded'
import DeleteRoundedIcon from '@mui/icons-material/DeleteRounded'
import MoreHorizRoundedIcon from '@mui/icons-material/MoreHorizRounded'
import type { AiDrawGateway } from '../../gateway/types'
import type { AiDrawController, AiDrawControllerState } from '../../controller/createController'
import type { PromptLibraryFolder, PromptLibraryPrompt } from '../../core/schema'
import { OverlayScrollArea } from '../components/OverlayScrollArea'
import { SortHandleButton, SortModeButton } from '../components/SortControls'
import { SortableItem, SortableRoot, SortableSection } from '../components/SortableDnd'

export type PromptDialogsProps = {
  gateway: AiDrawGateway
  controller: AiDrawController
  state: AiDrawControllerState
  promptHistoryOpen: boolean
  onPromptHistoryOpenChange: (open: boolean) => void
  promptHistoryQuery: string
  onPromptHistoryQueryChange: (q: string) => void
  promptHistoryMultiMode: boolean
  onPromptHistoryMultiModeChange: React.Dispatch<React.SetStateAction<boolean>>
  promptHistorySelectedSet: Set<string>
  promptHistorySelectedCount: number
  onTogglePromptHistorySelected: (text: string) => void
  onClearPromptHistorySelection: () => void
  promptHistoryFiltered: string[]
  promptHistoryDeleteConfirm: { open: boolean; texts: string[] }
  onPromptHistoryDeleteConfirmChange: React.Dispatch<React.SetStateAction<{ open: boolean; texts: string[] }>>
  promptHistoryItemMenu: { open: boolean; x: number; y: number; text: string }
  onPromptHistoryItemMenuChange: React.Dispatch<React.SetStateAction<{ open: boolean; x: number; y: number; text: string }>>
  promptLibOpen: boolean
  onPromptLibOpenChange: (open: boolean) => void
  promptFolders: PromptLibraryFolder[]
  activePromptFolderId: string
  activePromptFolder: PromptLibraryFolder | null
  activePrompts: PromptLibraryPrompt[]
  promptFolderIds: string[]
  activePromptIds: string[]
  promptFolderSortMode: boolean
  onPromptFolderSortModeChange: React.Dispatch<React.SetStateAction<boolean>>
  promptItemSortMode: boolean
  onPromptItemSortModeChange: React.Dispatch<React.SetStateAction<boolean>>
  onMovePromptFolder: (activeId: string, overId: string) => void
  onMovePromptItem: (activeId: string, overId: string) => void
  promptFolderMenu: { folderId: string; x: number; y: number; name: string }
  onPromptFolderMenuChange: React.Dispatch<React.SetStateAction<{ folderId: string; x: number; y: number; name: string }>>
  renamePromptFolderDialog: { open: boolean; folderId: string; name: string }
  onRenamePromptFolderDialogChange: React.Dispatch<React.SetStateAction<{ open: boolean; folderId: string; name: string }>>
  deletePromptFolderConfirm: { open: boolean; folderId: string; name: string }
  onDeletePromptFolderConfirmChange: React.Dispatch<React.SetStateAction<{ open: boolean; folderId: string; name: string }>>
  promptItemMenu: { el: HTMLElement | null; folderId: string; promptId: string }
  onPromptItemMenuChange: React.Dispatch<React.SetStateAction<{ el: HTMLElement | null; folderId: string; promptId: string }>>
  deletePromptConfirm: { open: boolean; folderId: string; promptId: string }
  onDeletePromptConfirmChange: React.Dispatch<React.SetStateAction<{ open: boolean; folderId: string; promptId: string }>>
  addPromptItemDialog: { open: boolean; text: string }
  onAddPromptItemDialogChange: React.Dispatch<React.SetStateAction<{ open: boolean; text: string }>>
}

export function PromptDialogs(props: PromptDialogsProps) {
  const {
    gateway,
    controller,
    state,
    promptHistoryOpen,
    onPromptHistoryOpenChange,
    promptHistoryQuery,
    onPromptHistoryQueryChange,
    promptHistoryMultiMode,
    onPromptHistoryMultiModeChange,
    promptHistorySelectedSet,
    promptHistorySelectedCount,
    onTogglePromptHistorySelected,
    onClearPromptHistorySelection,
    promptHistoryFiltered,
    promptHistoryDeleteConfirm,
    onPromptHistoryDeleteConfirmChange,
    promptHistoryItemMenu,
    onPromptHistoryItemMenuChange,
    promptLibOpen,
    onPromptLibOpenChange,
    promptFolders,
    activePromptFolderId,
    activePromptFolder,
    activePrompts,
    promptFolderIds,
    activePromptIds,
    promptFolderSortMode,
    onPromptFolderSortModeChange,
    promptItemSortMode,
    onPromptItemSortModeChange,
    onMovePromptFolder,
    onMovePromptItem,
    promptFolderMenu,
    onPromptFolderMenuChange,
    renamePromptFolderDialog,
    onRenamePromptFolderDialogChange,
    deletePromptFolderConfirm,
    onDeletePromptFolderConfirmChange,
    promptItemMenu,
    onPromptItemMenuChange,
    deletePromptConfirm,
    onDeletePromptConfirmChange,
    addPromptItemDialog,
    onAddPromptItemDialogChange,
  } = props
  const { host, clipboard } = gateway

  return (
    <>
      <Dialog
        open={promptHistoryOpen}
        onClose={() => onPromptHistoryOpenChange(false)}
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
              onClick={() => onPromptHistoryOpenChange(false)}
              aria-label="关闭提示词历史"
              sx={{ position: 'absolute', right: 8, top: 8, bgcolor: 'rgba(250,249,245,0.92)' }}
            >
              <CloseRoundedIcon fontSize="small" />
            </IconButton>

            <Stack spacing={1.25} sx={{ height: '100%' }}>
              <Stack direction="row" spacing={1} alignItems="center">
                <TextField
                  size="small"
                  value={promptHistoryQuery}
                  onChange={(e) => onPromptHistoryQueryChange(e.target.value)}
                  placeholder="搜索历史提示词"
                  fullWidth
                />

                <Button
                  size="small"
                  variant={promptHistoryMultiMode ? 'contained' : 'outlined'}
                  onClick={() => {
                    onPromptHistoryMultiModeChange((m) => {
                      const next = !m
                      if (!next) onClearPromptHistorySelection()
                      return next
                    })
                  }}
                >
                  {promptHistoryMultiMode ? '完成' : '多选'}
                </Button>

                {promptHistoryMultiMode ? (
                  <>
                    <Button
                      size="small"
                      variant="outlined"
                      color="error"
                      startIcon={<DeleteRoundedIcon fontSize="small" />}
                      disabled={!promptHistorySelectedCount}
                      onClick={() => {
                        const texts = Array.from(promptHistorySelectedSet)
                        if (!texts.length) return
                        onPromptHistoryDeleteConfirmChange({ open: true, texts })
                      }}
                    >
                      删除
                    </Button>
                    <Chip size="small" variant="outlined" color="primary" label={`已选 ${promptHistorySelectedCount} 条`} />
                  </>
                ) : null}
              </Stack>

              <OverlayScrollArea sx={{ flex: 1, minHeight: 0 }}>
                <Stack spacing={1} sx={{ pr: 0.5 }}>
                  {promptHistoryFiltered.length ? (
                    promptHistoryFiltered.map((t, idx) => {
                      const text = String(t || '')
                      const selected = promptHistoryMultiMode && promptHistorySelectedSet.has(String(text || '').trim())
                      return (
                        <Paper
                          key={`${idx}-${text.slice(0, 24)}`}
                          sx={{
                            p: 1,
                            cursor: 'pointer',
                            borderRadius: 2,
                            bgcolor: 'rgba(255,255,255,0.78)',
                            ...(selected ? { border: '1px solid', borderColor: 'primary.main' } : null),
                          }}
                          onClick={() => {
                            if (promptHistoryMultiMode) return onTogglePromptHistorySelected(text)
                            controller.setPrompt(text)
                            void clipboard
                              .writeText(text)
                              .then(() => host.toast('已复制并填入'))
                              .catch((e: any) => host.toast(`复制失败：${String(e?.message || e)}`))
                          }}
                          onContextMenu={(e) => {
                            e.preventDefault()
                            if (promptHistoryMultiMode) return
                            const s = String(text || '').trim()
                            if (!s) return
                            onPromptHistoryItemMenuChange({ open: true, x: e.clientX, y: e.clientY, text: s })
                          }}
                        >
                          {promptHistoryMultiMode ? (
                            <Checkbox
                              size="small"
                              checked={promptHistorySelectedSet.has(String(text || '').trim())}
                              onClick={(e) => {
                                e.preventDefault()
                                e.stopPropagation()
                              }}
                              onChange={() => onTogglePromptHistorySelected(text)}
                              inputProps={{ 'aria-label': '选择提示词' }}
                              sx={{ p: 0, mr: 1, mt: -0.25 }}
                            />
                          ) : null}
                          <Typography sx={{ fontSize: 13, whiteSpace: 'pre-wrap' }}>{text}</Typography>
                        </Paper>
                      )
                    })
                  ) : (
                    <Typography sx={{ fontSize: 13, color: 'text.secondary' }}>暂无历史提示词</Typography>
                  )}
                </Stack>
              </OverlayScrollArea>
            </Stack>
          </Box>
        </DialogContent>
      </Dialog>

      <Menu
        open={promptHistoryItemMenu.open}
        onClose={() => onPromptHistoryItemMenuChange({ open: false, x: 0, y: 0, text: '' })}
        anchorReference="anchorPosition"
        anchorPosition={promptHistoryItemMenu.open ? { top: promptHistoryItemMenu.y, left: promptHistoryItemMenu.x } : undefined}
      >
        <MenuItem
          onClick={() => {
            const text = promptHistoryItemMenu.text
            onPromptHistoryItemMenuChange({ open: false, x: 0, y: 0, text: '' })
            if (!text) return
            controller.setPrompt(text)
            void clipboard
              .writeText(text)
              .then(() => host.toast('已复制并填入'))
              .catch((e: any) => host.toast(`复制失败：${String(e?.message || e)}`))
          }}
        >
          使用
        </MenuItem>
        <MenuItem
          sx={{ color: 'error.main' }}
          onClick={() => {
            const text = promptHistoryItemMenu.text
            onPromptHistoryItemMenuChange({ open: false, x: 0, y: 0, text: '' })
            if (!text) return
            onPromptHistoryDeleteConfirmChange({ open: true, texts: [text] })
          }}
        >
          删除
        </MenuItem>
      </Menu>

      <Dialog
        open={promptHistoryDeleteConfirm.open}
        onClose={() => onPromptHistoryDeleteConfirmChange({ open: false, texts: [] })}
        fullWidth
        maxWidth="xs"
      >
        <DialogTitle>确认删除提示词？</DialogTitle>
        <DialogContent>
          <Typography sx={{ fontSize: 13, color: 'text.secondary' }}>
            将删除 {promptHistoryDeleteConfirm.texts.length} 条历史提示词（无法恢复）。
          </Typography>
        </DialogContent>
        <DialogActions>
          <Button onClick={() => onPromptHistoryDeleteConfirmChange({ open: false, texts: [] })}>取消</Button>
          <Button
            color="error"
            variant="contained"
            disabled={!promptHistoryDeleteConfirm.texts.length}
            onClick={() => {
              const texts = promptHistoryDeleteConfirm.texts.slice()
              onPromptHistoryDeleteConfirmChange({ open: false, texts: [] })
              if (!texts.length) return
              void controller.deletePromptHistoryItems(texts).then(
                () => {
                  onClearPromptHistorySelection()
                  host.toast('已删除')
                },
                (e: any) => host.toast(`删除失败：${String(e?.message || e)}`),
              )
            }}
          >
            删除
          </Button>
        </DialogActions>
      </Dialog>

      <Dialog
        open={promptLibOpen}
        onClose={() => onPromptLibOpenChange(false)}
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
              onClick={() => onPromptLibOpenChange(false)}
              aria-label="关闭提示词收藏夹"
              sx={{ position: 'absolute', right: 8, top: 8, bgcolor: 'rgba(250,249,245,0.92)' }}
            >
              <CloseRoundedIcon fontSize="small" />
            </IconButton>

            {state.promptLib.loading ? (
              <Typography sx={{ fontSize: 13, color: 'text.secondary' }}>加载中…</Typography>
            ) : (
              <Box sx={{ display: 'flex', gap: 2, height: '100%', minHeight: 420, pt: 1 }}>
                <Paper variant="outlined" sx={{ width: 240, p: 1, display: 'flex', flexDirection: 'column', gap: 1 }}>
                  <Stack direction="row" spacing={1} alignItems="center">
                    <Typography sx={{ fontSize: 12, color: 'text.secondary', flex: 1 }}>收藏夹</Typography>
                    <SortModeButton enabled={promptFolderSortMode} onClick={() => onPromptFolderSortModeChange((v) => !v)} />
                    <IconButton size="small" onClick={() => void controller.addPromptFolder('新收藏夹')} aria-label="新增收藏夹">
                      <AddRoundedIcon fontSize="small" />
                    </IconButton>
                  </Stack>
                  <OverlayScrollArea sx={{ flex: 1, minHeight: 0 }}>
                    <SortableRoot onMove={onMovePromptFolder}>
                      <SortableSection items={promptFolderIds}>
                        <Stack spacing={0.5} sx={{ pr: 0.5 }}>
                          {promptFolders.map((f) => (
                            <SortableItem key={f.id} id={f.id} disabled={!promptFolderSortMode}>
                              {({ setNodeRef, setHandleRef, handleProps, isDragging, style }) => (
                                <Button
                                  ref={setNodeRef}
                                  size="small"
                                  variant={f.id === activePromptFolderId ? 'contained' : 'text'}
                                  onClick={() => void controller.setActivePromptFolderId(f.id)}
                                  onContextMenu={(e) => {
                                    e.preventDefault()
                                    onPromptFolderMenuChange({ folderId: f.id, x: e.clientX, y: e.clientY, name: String(f.name || '') })
                                  }}
                                  sx={{
                                    justifyContent: 'flex-start',
                                    textTransform: 'none',
                                    width: '100%',
                                    opacity: isDragging ? 0.5 : 1,
                                  }}
                                  style={style}
                                >
                                  <SortHandleButton
                                    enabled={promptFolderSortMode}
                                    label={`拖拽排序 ${String(f.name || '收藏夹')}`}
                                    handleRef={setHandleRef}
                                    handleProps={handleProps}
                                    isDragging={isDragging}
                                    sx={{ mr: 0.5 }}
                                  />
                                  <Box sx={{ minWidth: 0, flex: 1, textAlign: 'left' }}>{f.name}</Box>
                                </Button>
                              )}
                            </SortableItem>
                          ))}
                        </Stack>
                      </SortableSection>
                    </SortableRoot>
                  </OverlayScrollArea>
                </Paper>

                <Paper variant="outlined" sx={{ flex: 1, p: 1.5, display: 'flex', flexDirection: 'column', gap: 1 }}>
                  <Stack direction="row" spacing={1} alignItems="center">
                    <Typography sx={{ fontSize: 12, color: 'text.secondary', flex: 1 }}>提示词</Typography>
                    <SortModeButton
                      enabled={promptItemSortMode}
                      onClick={() => onPromptItemSortModeChange((v) => !v)}
                      disabled={!activePrompts.length}
                    />
                    <IconButton
                      size="small"
                      onClick={() => onAddPromptItemDialogChange({ open: true, text: String(state.prompt || '') })}
                      aria-label="添加到当前收藏夹"
                    >
                      <AddRoundedIcon fontSize="small" />
                    </IconButton>
                  </Stack>
                  <OverlayScrollArea sx={{ flex: 1, minHeight: 0 }}>
                    <SortableRoot onMove={onMovePromptItem}>
                      <SortableSection items={activePromptIds}>
                        <Stack spacing={1} sx={{ pr: 0.5 }}>
                          {activePrompts.map((p) => (
                            <SortableItem key={p.id} id={p.id} disabled={!promptItemSortMode}>
                              {({ setNodeRef, setHandleRef, handleProps, isDragging, style }) => (
                                <Paper
                                  ref={setNodeRef}
                                  variant="outlined"
                                  sx={{ p: 1, cursor: 'pointer', position: 'relative', opacity: isDragging ? 0.5 : 1 }}
                                  style={style}
                                  onClick={() => {
                                    const text = String(p.text || '')
                                    void clipboard
                                      .writeText(text)
                                      .then(() => host.toast('已复制'))
                                      .catch((e: any) => host.toast(`复制失败：${String(e?.message || e)}`))
                                  }}
                                >
                                  <Box sx={{ display: 'flex', alignItems: 'flex-start', gap: 0.5, pr: 4 }}>
                                    <SortHandleButton
                                      enabled={promptItemSortMode}
                                      label="拖拽排序提示词"
                                      handleRef={setHandleRef}
                                      handleProps={handleProps}
                                      isDragging={isDragging}
                                      sx={{ mt: -0.25, ml: -0.5 }}
                                    />
                                    <Typography sx={{ fontSize: 13, whiteSpace: 'pre-wrap', flex: 1 }}>{p.text}</Typography>
                                  </Box>
                                  <IconButton
                                    size="small"
                                    onClick={(e) => {
                                      e.preventDefault()
                                      e.stopPropagation()
                                      onPromptItemMenuChange({
                                        el: e.currentTarget,
                                        folderId: String(activePromptFolder?.id || ''),
                                        promptId: p.id,
                                      })
                                    }}
                                    aria-label="更多操作"
                                    sx={{ position: 'absolute', right: 6, top: 6, bgcolor: 'rgba(250,249,245,0.92)' }}
                                  >
                                    <MoreHorizRoundedIcon fontSize="inherit" />
                                  </IconButton>
                                </Paper>
                              )}
                            </SortableItem>
                          ))}
                        </Stack>
                      </SortableSection>
                    </SortableRoot>
                  </OverlayScrollArea>
                </Paper>
              </Box>
            )}
          </Box>
        </DialogContent>
      </Dialog>

      <Menu
        open={!!promptFolderMenu.folderId}
        onClose={() => onPromptFolderMenuChange({ folderId: '', x: 0, y: 0, name: '' })}
        anchorReference="anchorPosition"
        anchorPosition={promptFolderMenu.folderId ? { top: promptFolderMenu.y, left: promptFolderMenu.x } : undefined}
      >
        <MenuItem
          onClick={() => {
            const fid = promptFolderMenu.folderId
            const name = promptFolderMenu.name
            onPromptFolderMenuChange({ folderId: '', x: 0, y: 0, name: '' })
            onRenamePromptFolderDialogChange({ open: true, folderId: fid, name })
          }}
        >
          重命名
        </MenuItem>
        <MenuItem
          onClick={() => {
            const fid = promptFolderMenu.folderId
            const name = promptFolderMenu.name
            onPromptFolderMenuChange({ folderId: '', x: 0, y: 0, name: '' })
            onDeletePromptFolderConfirmChange({ open: true, folderId: fid, name })
          }}
          sx={{ color: 'error.main' }}
        >
          删除
        </MenuItem>
      </Menu>

      <Dialog
        open={renamePromptFolderDialog.open}
        onClose={() => onRenamePromptFolderDialogChange({ open: false, folderId: '', name: '' })}
        fullWidth
        maxWidth="xs"
      >
        <DialogTitle>重命名收藏夹</DialogTitle>
        <DialogContent>
          <TextField
            size="small"
            label="名称"
            value={renamePromptFolderDialog.name}
            onChange={(e) => onRenamePromptFolderDialogChange((s) => ({ ...s, name: e.target.value }))}
            autoFocus
            fullWidth
          />
        </DialogContent>
        <DialogActions>
          <Button onClick={() => onRenamePromptFolderDialogChange({ open: false, folderId: '', name: '' })}>取消</Button>
          <Button
            variant="contained"
            onClick={() => {
              const fid = renamePromptFolderDialog.folderId
              const name = String(renamePromptFolderDialog.name || '').trim()
              onRenamePromptFolderDialogChange({ open: false, folderId: '', name: '' })
              if (!fid) return
              void controller.renamePromptFolder(fid, name)
            }}
            disabled={!String(renamePromptFolderDialog.name || '').trim()}
          >
            保存
          </Button>
        </DialogActions>
      </Dialog>

      <Dialog
        open={deletePromptFolderConfirm.open}
        onClose={() => onDeletePromptFolderConfirmChange({ open: false, folderId: '', name: '' })}
        fullWidth
        maxWidth="xs"
      >
        <DialogTitle>确认删除收藏夹？</DialogTitle>
        <DialogContent>
          <Typography sx={{ fontSize: 13, color: 'text.secondary' }}>将删除收藏夹及其中所有条目，此操作不可撤销。</Typography>
          <Typography sx={{ mt: 1, fontSize: 12 }}>{deletePromptFolderConfirm.name || '收藏夹'}</Typography>
        </DialogContent>
        <DialogActions>
          <Button onClick={() => onDeletePromptFolderConfirmChange({ open: false, folderId: '', name: '' })}>取消</Button>
          <Button
            color="error"
            variant="contained"
            onClick={() => {
              const fid = deletePromptFolderConfirm.folderId
              onDeletePromptFolderConfirmChange({ open: false, folderId: '', name: '' })
              if (!fid) return
              void controller.deletePromptFolder(fid)
            }}
          >
            删除
          </Button>
        </DialogActions>
      </Dialog>

      <Menu
        open={!!promptItemMenu.el}
        anchorEl={promptItemMenu.el}
        onClose={() => onPromptItemMenuChange({ el: null, folderId: '', promptId: '' })}
        anchorOrigin={{ vertical: 'bottom', horizontal: 'right' }}
        transformOrigin={{ vertical: 'top', horizontal: 'right' }}
      >
        <MenuItem
          onClick={() => {
            const folderId = promptItemMenu.folderId
            const promptId = promptItemMenu.promptId
            onPromptItemMenuChange({ el: null, folderId: '', promptId: '' })
            if (!folderId || !promptId) return
            onDeletePromptConfirmChange({ open: true, folderId, promptId })
          }}
          sx={{ color: 'error.main' }}
        >
          删除
        </MenuItem>
      </Menu>

      <Dialog
        open={deletePromptConfirm.open}
        onClose={() => onDeletePromptConfirmChange({ open: false, folderId: '', promptId: '' })}
        fullWidth
        maxWidth="xs"
      >
        <DialogTitle>确认删除条目？</DialogTitle>
        <DialogContent>
          <Typography sx={{ fontSize: 13, color: 'text.secondary' }}>此操作不可撤销。</Typography>
        </DialogContent>
        <DialogActions>
          <Button onClick={() => onDeletePromptConfirmChange({ open: false, folderId: '', promptId: '' })}>取消</Button>
          <Button
            color="error"
            variant="contained"
            onClick={() => {
              const fid = deletePromptConfirm.folderId
              const pid = deletePromptConfirm.promptId
              onDeletePromptConfirmChange({ open: false, folderId: '', promptId: '' })
              if (!fid || !pid) return
              void controller.deletePrompt(fid, pid)
            }}
          >
            删除
          </Button>
        </DialogActions>
      </Dialog>

      <Dialog
        open={addPromptItemDialog.open}
        onClose={() => onAddPromptItemDialogChange({ open: false, text: '' })}
        fullWidth
        maxWidth="sm"
      >
        <DialogTitle>新增条目</DialogTitle>
        <DialogContent>
          <TextField
            autoFocus
            fullWidth
            multiline
            minRows={5}
            label="内容"
            value={addPromptItemDialog.text}
            onChange={(e) => onAddPromptItemDialogChange((s) => ({ ...s, text: e.target.value }))}
            placeholder="输入要收藏的提示词…"
          />
        </DialogContent>
        <DialogActions>
          <Button onClick={() => onAddPromptItemDialogChange({ open: false, text: '' })}>取消</Button>
          <Button
            variant="contained"
            onClick={() => {
              const text = String(addPromptItemDialog.text || '').trim()
              onAddPromptItemDialogChange({ open: false, text: '' })
              if (!text) return
              void controller.addPromptToActiveFolder(text)
            }}
            disabled={!String(addPromptItemDialog.text || '').trim()}
          >
            添加
          </Button>
        </DialogActions>
      </Dialog>
    </>
  )
}
