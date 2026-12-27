import * as React from 'react'
import {
  Box,
  Button,
  Checkbox,
  Chip,
  Collapse,
  Dialog,
  DialogActions,
  DialogContent,
  DialogTitle,
  Divider,
  FormControlLabel,
  FormGroup,
  IconButton,
  List,
  ListItemButton,
  ListItemIcon,
  ListItemText,
  Menu,
  MenuItem,
  Paper,
  Stack,
  TextField,
  Typography,
} from '@mui/material'
import ChevronRightRoundedIcon from '@mui/icons-material/ChevronRightRounded'
import CloseRoundedIcon from '@mui/icons-material/CloseRounded'
import CreateNewFolderRoundedIcon from '@mui/icons-material/CreateNewFolderRounded'
import DeleteRoundedIcon from '@mui/icons-material/DeleteRounded'
import ExpandMoreRoundedIcon from '@mui/icons-material/ExpandMoreRounded'
import FolderOpenRoundedIcon from '@mui/icons-material/FolderOpenRounded'
import MoreHorizRoundedIcon from '@mui/icons-material/MoreHorizRounded'
import TaskAltRoundedIcon from '@mui/icons-material/TaskAltRounded'
import type { AiDrawGateway } from '../../gateway/types'
import type { AiDrawController, AiDrawControllerState } from '../../controller/createController'
import { OverlayScrollArea } from '../components/OverlayScrollArea'
import { SortHandleButton, SortModeButton } from '../components/SortControls'
import { SortableItem, SortableRoot, SortableSection, rectSortingStrategy } from '../components/SortableDnd'

export type AssignRefFolderDialogState = {
  open: boolean
  mode: 'set' | 'add'
  paths: string[]
  folderIds: string[]
}

export type RefLibraryDialogProps = {
  gateway: AiDrawGateway
  controller: AiDrawController
  state: AiDrawControllerState
  open: boolean
  onClose: () => void
  refActiveView: { kind: 'all' | 'folder'; folderId?: string }
  getActiveRefLibraryFolderId: () => string
  refVisiblePathsAll: string[]
  refLibraryLimit: number
  refLibraryScrollRef: React.RefObject<HTMLDivElement>
  refLibrarySentinelRef: React.RefObject<HTMLDivElement>
  refRootFolderIds: string[]
  refFolderById: Map<string, any>
  refChildrenByParent: Map<string, string[]>
  refFolderImageCountById: Record<string, number>
  getRefItemFolderIds: (p: string) => string[]
  refFolderExpanded: Record<string, boolean>
  onRefFolderExpandedChange: React.Dispatch<React.SetStateAction<Record<string, boolean>>>
  refFolderSortMode: boolean
  onRefFolderSortModeChange: React.Dispatch<React.SetStateAction<boolean>>
  refItemSortMode: boolean
  onRefItemSortModeChange: React.Dispatch<React.SetStateAction<boolean>>
  onMoveRefFolder: (activeId: string, overId: string) => void
  onMoveRefItem: (activeId: string, overId: string) => void
  refMultiMode: boolean
  onRefMultiModeChange: React.Dispatch<React.SetStateAction<boolean>>
  refSelectedPaths: string[]
  refSelectedSet: Set<string>
  refSelectedCount: number
  refLibrarySelectedPathSet: Set<string>
  onToggleRefSelected: (path: string) => void
  onClearRefSelection: () => void
  refMultiBusy: boolean
  onRefMultiBusyChange: (busy: boolean) => void
  refMultiDeleteConfirm: { open: boolean; paths: string[] }
  onRefMultiDeleteConfirmChange: React.Dispatch<React.SetStateAction<{ open: boolean; paths: string[] }>>
  refLibraryItemMenu: { el: HTMLElement | null; path: string }
  onRefLibraryItemMenuChange: React.Dispatch<React.SetStateAction<{ el: HTMLElement | null; path: string }>>
  refFolderMenu: { folderId: string; x: number; y: number; name: string }
  onRefFolderMenuChange: React.Dispatch<React.SetStateAction<{ folderId: string; x: number; y: number; name: string }>>
  addRefFolderDialog: { open: boolean; parentId: string | null; name: string }
  onAddRefFolderDialogChange: React.Dispatch<React.SetStateAction<{ open: boolean; parentId: string | null; name: string }>>
  renameRefFolderDialog: { open: boolean; folderId: string; name: string }
  onRenameRefFolderDialogChange: React.Dispatch<React.SetStateAction<{ open: boolean; folderId: string; name: string }>>
  deleteRefFolderConfirm: { open: boolean; folderId: string; name: string }
  onDeleteRefFolderConfirmChange: React.Dispatch<React.SetStateAction<{ open: boolean; folderId: string; name: string }>>
  assignRefFolderDialog: AssignRefFolderDialogState
  onAssignRefFolderDialogChange: React.Dispatch<React.SetStateAction<AssignRefFolderDialogState>>
  onOpenLightbox: (path: string) => void
}

export function RefLibraryDialog(props: RefLibraryDialogProps) {
  const {
    gateway,
    controller,
    state,
    open,
    onClose,
    refActiveView,
    getActiveRefLibraryFolderId,
    refVisiblePathsAll,
    refLibraryLimit,
    refLibraryScrollRef,
    refLibrarySentinelRef,
    refRootFolderIds,
    refFolderById,
    refChildrenByParent,
    refFolderImageCountById,
    getRefItemFolderIds,
    refFolderExpanded,
    onRefFolderExpandedChange,
    refFolderSortMode,
    onRefFolderSortModeChange,
    refItemSortMode,
    onRefItemSortModeChange,
    onMoveRefFolder,
    onMoveRefItem,
    refMultiMode,
    onRefMultiModeChange,
    refSelectedPaths,
    refSelectedSet,
    refSelectedCount,
    refLibrarySelectedPathSet,
    onToggleRefSelected,
    onClearRefSelection,
    refMultiBusy,
    onRefMultiBusyChange,
    refMultiDeleteConfirm,
    onRefMultiDeleteConfirmChange,
    refLibraryItemMenu,
    onRefLibraryItemMenuChange,
    refFolderMenu,
    onRefFolderMenuChange,
    addRefFolderDialog,
    onAddRefFolderDialogChange,
    renameRefFolderDialog,
    onRenameRefFolderDialogChange,
    deleteRefFolderConfirm,
    onDeleteRefFolderConfirmChange,
    assignRefFolderDialog,
    onAssignRefFolderDialogChange,
    onOpenLightbox,
  } = props
  const { host } = gateway

  return (
    <Dialog
      open={open}
      onClose={onClose}
      fullWidth
      maxWidth="md"
      PaperProps={{ sx: { height: 680, maxHeight: '90vh' } }}
    >
      <DialogTitle sx={{ pr: 1 }}>
        <Stack direction="row" spacing={1} alignItems="center">
          <Typography sx={{ fontSize: 16, fontWeight: 700 }}>参考图库</Typography>
          <Box sx={{ flex: 1 }} />
          <IconButton size="small" onClick={onClose} aria-label="关闭参考图库">
            <CloseRoundedIcon fontSize="small" />
          </IconButton>
        </Stack>
      </DialogTitle>
      <DialogContent sx={{ display: 'flex', flexDirection: 'column', height: '100%', overflow: 'hidden' }}>
        <Stack direction="row" spacing={1} alignItems="center" sx={{ mb: 1.5 }}>
          <Button size="small" variant="outlined" onClick={() => void controller.refreshRefLibrary()} disabled={state.refLibrary.loading}>
            刷新
          </Button>
          <Button
            size="small"
            variant="contained"
            onClick={() => void controller.importRefLibraryFromPicker(getActiveRefLibraryFolderId())}
            disabled={state.refLibrary.busy}
          >
            {refActiveView.kind === 'folder' ? '导入到当前收藏夹' : '导入图片到参考库'}
          </Button>
          <Chip size="small" variant="outlined" label="Ctrl+V 粘贴图片" />
          <Box sx={{ flex: 1 }} />
          <Button
            size="small"
            variant={refMultiMode ? 'contained' : 'outlined'}
            startIcon={<TaskAltRoundedIcon fontSize="small" />}
            disabled={state.refLibrary.loading || refMultiBusy}
            onClick={() => {
              onRefMultiModeChange((v) => {
                const next = !v
                if (!next) onClearRefSelection()
                return next
              })
            }}
          >
            {refMultiMode ? '完成' : '多选'}
          </Button>
          {refMultiMode ? (
            <>
              <Button
                size="small"
                variant="outlined"
                startIcon={<FolderOpenRoundedIcon fontSize="small" />}
                disabled={!refSelectedCount || refMultiBusy}
                onClick={() => {
                  const paths = refSelectedPaths.slice()
                  if (!paths.length) return
                  onAssignRefFolderDialogChange({ open: true, mode: 'add', paths, folderIds: [] })
                }}
              >
                收藏到收藏夹
              </Button>
              <Button
                size="small"
                variant="outlined"
                color="error"
                startIcon={<DeleteRoundedIcon fontSize="small" />}
                disabled={!refSelectedCount || refMultiBusy}
                onClick={() => {
                  const paths = refSelectedPaths.slice()
                  if (!paths.length) return
                  onRefMultiDeleteConfirmChange({ open: true, paths })
                }}
              >
                删除
              </Button>
              <Chip size="small" variant="outlined" color="primary" label={`已选 ${refSelectedCount} 张`} />
            </>
          ) : null}
          <Chip
            size="small"
            variant="outlined"
            label={
              refActiveView.kind === 'all'
                ? `共 ${state.refLibrary.paths.length} 张`
                : `当前 ${refVisiblePathsAll.length} 张 / 共 ${state.refLibrary.paths.length} 张`
            }
          />
        </Stack>

        <Box sx={{ flex: 1, minHeight: 0, overflow: 'hidden' }}>
          {state.refLibrary.loading ? (
            <Typography sx={{ fontSize: 13, color: 'text.secondary' }}>加载中…</Typography>
          ) : (
            <Box sx={{ display: 'flex', gap: 1, height: '100%', minHeight: 0 }}>
              <Paper variant="outlined" sx={{ width: 260, flexShrink: 0, overflow: 'hidden', display: 'flex', flexDirection: 'column' }}>
                <Stack direction="row" spacing={1} alignItems="center" sx={{ px: 1, py: 0.75 }}>
                  <Typography sx={{ fontSize: 12, color: 'text.secondary', flex: 1 }}>收藏夹</Typography>
                  <SortModeButton enabled={refFolderSortMode} onClick={() => onRefFolderSortModeChange((v) => !v)} />
                  <IconButton
                    size="small"
                    onClick={() => onAddRefFolderDialogChange({ open: true, parentId: null, name: '' })}
                    aria-label="新增收藏夹"
                  >
                    <CreateNewFolderRoundedIcon fontSize="small" />
                  </IconButton>
                </Stack>
                <Divider />

                <OverlayScrollArea sx={{ flex: 1, minHeight: 0 }}>
                  <List dense disablePadding>
                    <ListItemButton selected={refActiveView.kind === 'all'} onClick={() => void controller.setRefLibraryView({ kind: 'all' })}>
                      <ListItemText primary="全部" secondary={state.refLibrary.paths.length ? `${state.refLibrary.paths.length} 张` : undefined} />
                    </ListItemButton>
                    <Divider sx={{ my: 0.5 }} />
                    <SortableRoot onMove={onMoveRefFolder}>
                      <SortableSection items={refRootFolderIds}>
                        {refRootFolderIds.map((fid) => {
                          const renderNode = (id: string, depth: number): React.ReactNode => {
                            const f: any = refFolderById.get(id)
                            if (!f) return null
                            const children = refChildrenByParent.get(id) || []
                            const expanded = refFolderExpanded[id] !== false
                            const selected = refActiveView.kind === 'folder' && String(refActiveView.folderId || '').trim() === id
                            const count = refFolderImageCountById[id] || 0
                            const siblingIds = refChildrenByParent.get(String(f.parentId || '')) || []
                            return (
                              <React.Fragment key={id}>
                                <SortableSection items={siblingIds}>
                                  <SortableItem id={id} disabled={!refFolderSortMode}>
                                    {({ setNodeRef, setHandleRef, handleProps, isDragging, style }) => (
                                      <ListItemButton
                                        ref={setNodeRef}
                                        selected={selected}
                                        sx={{ pl: 1 + depth * 2, opacity: isDragging ? 0.5 : 1 }}
                                        style={style}
                                        onClick={() => void controller.setRefLibraryView({ kind: 'folder', folderId: id })}
                                        onContextMenu={(e) => {
                                          e.preventDefault()
                                          onRefFolderMenuChange({ folderId: id, x: e.clientX, y: e.clientY, name: String(f.name || '') })
                                        }}
                                      >
                                        <ListItemIcon sx={{ minWidth: 28 }}>
                                          {children.length ? (
                                            <IconButton
                                              size="small"
                                              onClick={(e) => {
                                                e.preventDefault()
                                                e.stopPropagation()
                                                onRefFolderExpandedChange((m) => ({ ...m, [id]: !(m[id] !== false) }))
                                              }}
                                              aria-label={expanded ? '收起' : '展开'}
                                            >
                                              {expanded ? <ExpandMoreRoundedIcon fontSize="small" /> : <ChevronRightRoundedIcon fontSize="small" />}
                                            </IconButton>
                                          ) : (
                                            <FolderOpenRoundedIcon fontSize="small" />
                                          )}
                                        </ListItemIcon>
                                        <ListItemText primary={String(f.name || '收藏夹')} secondary={count ? `${count} 张` : undefined} />
                                        <SortHandleButton
                                          enabled={refFolderSortMode}
                                          label="拖拽排序收藏夹"
                                          handleRef={setHandleRef}
                                          handleProps={handleProps}
                                          isDragging={isDragging}
                                        />
                                      </ListItemButton>
                                    )}
                                  </SortableItem>
                                </SortableSection>
                                {children.length ? (
                                  <Collapse in={expanded} timeout="auto" unmountOnExit>
                                    {children.map((cid) => renderNode(cid, depth + 1))}
                                  </Collapse>
                                ) : null}
                              </React.Fragment>
                            )
                          }
                          return renderNode(fid, 0)
                        })}
                      </SortableSection>
                    </SortableRoot>
                  </List>
                </OverlayScrollArea>
              </Paper>

              <OverlayScrollArea sx={{ flex: 1, minWidth: 0 }} scrollRef={refLibraryScrollRef}>
                {refActiveView.kind === 'folder' ? (
                  <Stack direction="row" spacing={1} alignItems="center" sx={{ mb: 1 }}>
                    <Typography sx={{ fontSize: 12, color: 'text.secondary', flex: 1 }}>当前收藏夹条目</Typography>
                    <SortModeButton
                      enabled={refItemSortMode}
                      onClick={() => onRefItemSortModeChange((v) => !v)}
                      disabled={!refVisiblePathsAll.length}
                    />
                  </Stack>
                ) : null}
                {refVisiblePathsAll.length ? (
                  <SortableRoot onMove={onMoveRefItem}>
                    <SortableSection items={refVisiblePathsAll.slice(0, refLibraryLimit)} strategy={rectSortingStrategy}>
                      <Box
                        sx={{
                          display: 'grid',
                          gridTemplateColumns: 'repeat(auto-fill, minmax(140px, 1fr))',
                          gap: 1,
                        }}
                      >
                        {refVisiblePathsAll.slice(0, refLibraryLimit).map((p) => {
                          const slot = state.refLibrary.itemsByPath[p] || { dataUrl: '', loading: false, error: '' }
                          const name = p.split(/[\\/]/).pop() || p
                          const selected = refMultiMode ? refSelectedSet.has(p) : refLibrarySelectedPathSet.has(p)
                          const interactive = refMultiMode || selected || !!slot.dataUrl
                          const allowItemReorder = refActiveView.kind === 'folder' && refItemSortMode
                          return (
                            <SortableItem key={p} id={p} disabled={!allowItemReorder}>
                              {({ setNodeRef, setHandleRef, handleProps, isDragging, style }) => (
                                <Paper
                                  ref={setNodeRef}
                                  variant="outlined"
                                  sx={{
                                    p: 1,
                                    display: 'flex',
                                    flexDirection: 'column',
                                    gap: 1,
                                    opacity: isDragging ? 0.5 : 1,
                                    ...(selected
                                      ? {
                                          borderColor: 'primary.main',
                                          boxShadow: '0 0 0 1px rgba(60,120,200,0.16) inset',
                                        }
                                      : null),
                                  }}
                                  style={style}
                                >
                                  <Box
                                    sx={{
                                      position: 'relative',
                                      height: 96,
                                      borderRadius: 2,
                                      bgcolor: '#fff',
                                      display: 'flex',
                                      alignItems: 'center',
                                      justifyContent: 'center',
                                      overflow: 'hidden',
                                      cursor: interactive ? 'pointer' : 'default',
                                    }}
                                    role={interactive ? 'button' : undefined}
                                    tabIndex={interactive ? 0 : undefined}
                                    onClick={(e) => {
                                      if (e.ctrlKey) {
                                        e.preventDefault()
                                        e.stopPropagation()
                                        onOpenLightbox(p)
                                        return
                                      }
                                      if (refMultiMode) return onToggleRefSelected(p)
                                      if (!selected && !slot.dataUrl) return
                                      void controller.addRefImageFromLibrary(p)
                                    }}
                                    onKeyDown={(e) => {
                                      if (e.key !== 'Enter' && e.key !== ' ') return
                                      e.preventDefault()
                                      if (refMultiMode) return onToggleRefSelected(p)
                                      if (!selected && !slot.dataUrl) return
                                      void controller.addRefImageFromLibrary(p)
                                    }}
                                  >
                                    <SortHandleButton
                                      enabled={allowItemReorder}
                                      label="拖拽排序图片"
                                      handleRef={setHandleRef}
                                      handleProps={handleProps}
                                      isDragging={isDragging}
                                      sx={{ position: 'absolute', left: refMultiMode ? 28 : 2, top: 2, zIndex: 2, bgcolor: 'rgba(250,249,245,0.92)' }}
                                    />
                                    {refMultiMode ? (
                                      <Checkbox
                                        size="small"
                                        checked={refSelectedSet.has(p)}
                                        onClick={(e) => {
                                          e.preventDefault()
                                          e.stopPropagation()
                                        }}
                                        onChange={() => onToggleRefSelected(p)}
                                        inputProps={{ 'aria-label': `选择 ${name}` }}
                                        sx={{ position: 'absolute', left: 2, top: 2, bgcolor: 'rgba(250,249,245,0.92)' }}
                                      />
                                    ) : selected ? (
                                      <Box
                                        sx={{
                                          position: 'absolute',
                                          left: 6,
                                          top: 6,
                                          width: 24,
                                          height: 24,
                                          borderRadius: 999,
                                          bgcolor: 'rgba(250,249,245,0.92)',
                                          color: 'primary.main',
                                          display: 'flex',
                                          alignItems: 'center',
                                          justifyContent: 'center',
                                        }}
                                      >
                                        <TaskAltRoundedIcon fontSize="small" />
                                      </Box>
                                    ) : null}
                                    <IconButton
                                      size="small"
                                      onClick={(e) => {
                                        e.preventDefault()
                                        e.stopPropagation()
                                        onRefLibraryItemMenuChange({ el: e.currentTarget, path: p })
                                      }}
                                      aria-label="更多操作"
                                      sx={{ position: 'absolute', right: 4, top: 4, bgcolor: 'rgba(250,249,245,0.92)' }}
                                    >
                                      <MoreHorizRoundedIcon fontSize="inherit" />
                                    </IconButton>

                                    {slot.dataUrl ? (
                                      <Box component="img" src={slot.dataUrl} alt={name} sx={{ width: '100%', height: '100%', objectFit: 'cover' }} />
                                    ) : slot.loading ? (
                                      <Typography sx={{ fontSize: 12, color: 'text.secondary' }}>加载中…</Typography>
                                    ) : slot.error ? (
                                      <Typography sx={{ fontSize: 12, color: 'error.main' }}>加载失败</Typography>
                                    ) : (
                                      <Typography sx={{ fontSize: 12, color: 'text.secondary' }}>未加载</Typography>
                                    )}
                                  </Box>

                                  <Typography sx={{ fontSize: 12 }} noWrap title={name}>
                                    {name}
                                  </Typography>
                                </Paper>
                              )}
                            </SortableItem>
                          )
                        })}
                      </Box>
                    </SortableSection>
                  </SortableRoot>
                ) : (
                  <Typography sx={{ fontSize: 13, color: 'text.secondary' }}>
                    {state.refLibrary.paths.length
                      ? refActiveView.kind === 'folder'
                        ? '当前收藏夹为空。先点左侧“全部”，在图片菜单里把图片收藏进来。'
                        : '暂无图片。'
                      : '参考库为空。你可以点上面的“导入图片到参考库”，也可以直接 Ctrl+V 粘贴图片。'}
                  </Typography>
                )}

                {refVisiblePathsAll.length > refLibraryLimit ? (
                  <Box ref={refLibrarySentinelRef} aria-hidden sx={{ height: 1, width: '100%' }} />
                ) : null}
              </OverlayScrollArea>
            </Box>
          )}
        </Box>

        <Menu
          open={!!refLibraryItemMenu.el}
          anchorEl={refLibraryItemMenu.el}
          onClose={() => onRefLibraryItemMenuChange({ el: null, path: '' })}
          anchorOrigin={{ vertical: 'bottom', horizontal: 'right' }}
          transformOrigin={{ vertical: 'top', horizontal: 'right' }}
        >
          <MenuItem
            onClick={() => {
              const p = refLibraryItemMenu.path
              onRefLibraryItemMenuChange({ el: null, path: '' })
              if (!p) return
              onAssignRefFolderDialogChange({ open: true, mode: 'set', paths: [p], folderIds: getRefItemFolderIds(p) })
            }}
          >
            收藏到收藏夹…
          </MenuItem>
          {refActiveView.kind === 'folder' ? (
            <MenuItem
              onClick={() => {
                const p = refLibraryItemMenu.path
                const fid = String(refActiveView.folderId || '').trim()
                onRefLibraryItemMenuChange({ el: null, path: '' })
                if (!p || !fid) return
                const cur = getRefItemFolderIds(p)
                const has = cur.includes(fid)
                const next = has ? cur.filter((x) => x !== fid) : cur.concat([fid])
                void controller.setRefItemFolderIds(p, next)
              }}
            >
              {(() => {
                const p = refLibraryItemMenu.path
                const fid = String(refActiveView.folderId || '').trim()
                const has = p && fid ? getRefItemFolderIds(p).includes(fid) : false
                return has ? '从当前收藏夹移除' : '添加到当前收藏夹'
              })()}
            </MenuItem>
          ) : null}
          <Divider />
          <MenuItem
            onClick={() => {
              const p = refLibraryItemMenu.path
              onRefLibraryItemMenuChange({ el: null, path: '' })
              if (p) void controller.deleteRefLibraryItem(p)
            }}
            sx={{ color: 'error.main' }}
          >
            删除
          </MenuItem>
        </Menu>

        <Menu
          open={!!refFolderMenu.folderId}
          onClose={() => onRefFolderMenuChange({ folderId: '', x: 0, y: 0, name: '' })}
          anchorReference="anchorPosition"
          anchorPosition={refFolderMenu.folderId ? { top: refFolderMenu.y, left: refFolderMenu.x } : undefined}
        >
          <MenuItem
            onClick={() => {
              const fid = refFolderMenu.folderId
              onRefFolderMenuChange({ folderId: '', x: 0, y: 0, name: '' })
              onAddRefFolderDialogChange({ open: true, parentId: fid, name: '' })
            }}
          >
            新建子收藏夹
          </MenuItem>
          <MenuItem
            onClick={() => {
              const fid = refFolderMenu.folderId
              const name = refFolderMenu.name
              onRefFolderMenuChange({ folderId: '', x: 0, y: 0, name: '' })
              onRenameRefFolderDialogChange({ open: true, folderId: fid, name })
            }}
          >
            重命名
          </MenuItem>
          <Divider />
          <MenuItem
            onClick={() => {
              const fid = refFolderMenu.folderId
              const name = refFolderMenu.name
              onRefFolderMenuChange({ folderId: '', x: 0, y: 0, name: '' })
              onDeleteRefFolderConfirmChange({ open: true, folderId: fid, name })
            }}
            sx={{ color: 'error.main' }}
          >
            删除
          </MenuItem>
        </Menu>

        <Dialog
          open={addRefFolderDialog.open}
          onClose={() => onAddRefFolderDialogChange({ open: false, parentId: null, name: '' })}
          fullWidth
          maxWidth="xs"
        >
          <DialogTitle>{addRefFolderDialog.parentId ? '新建子收藏夹' : '新建收藏夹'}</DialogTitle>
          <DialogContent>
            <TextField
              autoFocus
              label="名称"
              value={addRefFolderDialog.name}
              onChange={(e) => onAddRefFolderDialogChange((d) => ({ ...d, name: e.target.value }))}
              fullWidth
              sx={{ mt: 1 }}
            />
          </DialogContent>
          <DialogActions>
            <Button onClick={() => onAddRefFolderDialogChange({ open: false, parentId: null, name: '' })}>取消</Button>
            <Button
              variant="contained"
              onClick={() => {
                const { name, parentId } = addRefFolderDialog
                onAddRefFolderDialogChange({ open: false, parentId: null, name: '' })
                void controller.addRefFolder(name, parentId)
              }}
            >
              创建
            </Button>
          </DialogActions>
        </Dialog>

        <Dialog
          open={renameRefFolderDialog.open}
          onClose={() => onRenameRefFolderDialogChange({ open: false, folderId: '', name: '' })}
          fullWidth
          maxWidth="xs"
        >
          <DialogTitle>重命名收藏夹</DialogTitle>
          <DialogContent>
            <TextField
              autoFocus
              label="名称"
              value={renameRefFolderDialog.name}
              onChange={(e) => onRenameRefFolderDialogChange((d) => ({ ...d, name: e.target.value }))}
              fullWidth
              sx={{ mt: 1 }}
            />
          </DialogContent>
          <DialogActions>
            <Button onClick={() => onRenameRefFolderDialogChange({ open: false, folderId: '', name: '' })}>取消</Button>
            <Button
              variant="contained"
              onClick={() => {
                const { folderId, name } = renameRefFolderDialog
                onRenameRefFolderDialogChange({ open: false, folderId: '', name: '' })
                void controller.renameRefFolder(folderId, name)
              }}
            >
              保存
            </Button>
          </DialogActions>
        </Dialog>

        <Dialog
          open={deleteRefFolderConfirm.open}
          onClose={() => onDeleteRefFolderConfirmChange({ open: false, folderId: '', name: '' })}
          fullWidth
          maxWidth="xs"
        >
          <DialogTitle>删除收藏夹</DialogTitle>
          <DialogContent>
            <Typography sx={{ fontSize: 13, color: 'text.secondary', mt: 1 }}>
              将删除“{deleteRefFolderConfirm.name || '收藏夹'}”以及它的所有子收藏夹；图片文件本身不会被删除，只会取消收藏关系。
            </Typography>
          </DialogContent>
          <DialogActions>
            <Button onClick={() => onDeleteRefFolderConfirmChange({ open: false, folderId: '', name: '' })}>取消</Button>
            <Button
              color="error"
              variant="contained"
              onClick={() => {
                const fid = deleteRefFolderConfirm.folderId
                onDeleteRefFolderConfirmChange({ open: false, folderId: '', name: '' })
                if (fid) void controller.deleteRefFolder(fid)
              }}
            >
              删除
            </Button>
          </DialogActions>
        </Dialog>

        <Dialog
          open={assignRefFolderDialog.open}
          onClose={() => onAssignRefFolderDialogChange({ open: false, mode: 'set', paths: [], folderIds: [] })}
          fullWidth
          maxWidth="sm"
        >
          <DialogTitle>
            {assignRefFolderDialog.mode === 'add' && assignRefFolderDialog.paths.length > 1
              ? `批量收藏到收藏夹（${assignRefFolderDialog.paths.length} 张）`
              : '收藏到收藏夹'}
          </DialogTitle>
          <DialogContent>
            <Typography sx={{ fontSize: 12, color: 'text.secondary', mt: 0.5 }}>
              {assignRefFolderDialog.mode === 'add'
                ? '将把选中的图片添加到勾选的收藏夹（不会移除原有收藏）。'
                : '同一张图片可以被多个收藏夹收藏。'}
            </Typography>
            <FormGroup sx={{ mt: 1 }}>
              {(() => {
                const selected = new Set(assignRefFolderDialog.folderIds)
                const render = (parent: string, depth: number): React.ReactNode[] => {
                  const ids = refChildrenByParent.get(parent) || []
                  const out: React.ReactNode[] = []
                  for (const id of ids) {
                    const f: any = refFolderById.get(id)
                    if (!f) continue
                    out.push(
                      <Box key={id} sx={{ pl: depth * 2 }}>
                        <FormControlLabel
                          control={
                            <Checkbox
                              checked={selected.has(id)}
                              onChange={(e) => {
                                const checked = e.target.checked
                                onAssignRefFolderDialogChange((d) => {
                                  const cur = Array.isArray(d.folderIds) ? d.folderIds : []
                                  const has = cur.includes(id)
                                  const next = checked ? (has ? cur : cur.concat([id])) : cur.filter((x) => x !== id)
                                  return { ...d, folderIds: next }
                                })
                              }}
                            />
                          }
                          label={String(f.name || '收藏夹')}
                        />
                      </Box>,
                    )
                    out.push(...render(id, depth + 1))
                  }
                  return out
                }
                return render('', 0)
              })()}
            </FormGroup>
          </DialogContent>
          <DialogActions>
            <Button
              disabled={refMultiBusy}
              onClick={() => onAssignRefFolderDialogChange({ open: false, mode: 'set', paths: [], folderIds: [] })}
            >
              取消
            </Button>
            <Button
              variant="contained"
              disabled={refMultiBusy}
              onClick={() => {
                const d = assignRefFolderDialog
                onAssignRefFolderDialogChange({ open: false, mode: 'set', paths: [], folderIds: [] })

                const uniq: string[] = []
                for (const x of Array.isArray(d.paths) ? d.paths : []) {
                  const p = String(x || '').trim()
                  if (!p) continue
                  if (!uniq.includes(p)) uniq.push(p)
                  if (uniq.length >= 5000) break
                }
                if (!uniq.length) return

                onRefMultiBusyChange(true)
                void (async () => {
                  try {
                    if (d.mode === 'set') {
                      await controller.setRefItemFolderIds(uniq[0], d.folderIds)
                      return
                    }
                    for (const p of uniq) {
                      const cur = getRefItemFolderIds(p)
                      const next = Array.from(new Set(cur.concat(d.folderIds))).filter(Boolean)
                      await controller.setRefItemFolderIds(p, next)
                    }
                    onClearRefSelection()
                    host.toast(`已批量收藏 ${uniq.length} 张`)
                  } finally {
                    onRefMultiBusyChange(false)
                  }
                })()
              }}
            >
              保存
            </Button>
          </DialogActions>
        </Dialog>

        <Dialog
          open={refMultiDeleteConfirm.open}
          onClose={() => onRefMultiDeleteConfirmChange({ open: false, paths: [] })}
          fullWidth
          maxWidth="xs"
        >
          <DialogTitle>删除选中图片？</DialogTitle>
          <DialogContent>
            <Typography sx={{ fontSize: 13, color: 'text.secondary', mt: 0.5 }}>
              将删除 {refMultiDeleteConfirm.paths.length} 张图片（无法恢复）。
            </Typography>
          </DialogContent>
          <DialogActions>
            <Button disabled={refMultiBusy} onClick={() => onRefMultiDeleteConfirmChange({ open: false, paths: [] })}>
              取消
            </Button>
            <Button
              color="error"
              variant="contained"
              disabled={refMultiBusy || !refMultiDeleteConfirm.paths.length}
              onClick={() => {
                const paths = refMultiDeleteConfirm.paths.slice()
                onRefMultiDeleteConfirmChange({ open: false, paths: [] })
                if (!paths.length) return
                onRefMultiBusyChange(true)
                void (async () => {
                  try {
                    await controller.deleteRefLibraryItems(paths)
                    onClearRefSelection()
                  } finally {
                    onRefMultiBusyChange(false)
                  }
                })()
              }}
            >
              删除
            </Button>
          </DialogActions>
        </Dialog>
      </DialogContent>
    </Dialog>
  )
}
