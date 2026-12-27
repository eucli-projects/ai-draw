import * as React from 'react'
import { Box } from '@mui/material'

export function EditImageSelector(props: {
  dataUrl: string
  sel: { x: number; y: number; w: number; h: number } | null
  onSelChange: (sel: { x: number; y: number; w: number; h: number } | null) => void
}) {
  const { dataUrl, sel, onSelChange } = props
  const hostRef = React.useRef<HTMLDivElement | null>(null)
  const imgRef = React.useRef<HTMLImageElement | null>(null)
  const dragRef = React.useRef<{ pointerId: number; startX: number; startY: number; moved: boolean } | null>(null)
  const cleanupRef = React.useRef<(() => void) | null>(null)

  const [imgBox, setImgBox] = React.useState<{ left: number; top: number; width: number; height: number } | null>(null)

  const clamp01 = (v: number) => Math.max(0, Math.min(1, v))

  const recomputeImgBox = React.useCallback(() => {
    const host = hostRef.current
    const img = imgRef.current
    if (!host || !img) return
    const hr = host.getBoundingClientRect()
    const ir = img.getBoundingClientRect()
    const width = Math.max(0, ir.width)
    const height = Math.max(0, ir.height)
    // ir 相对 host 的偏移（用于绘制选区 overlay）。
    setImgBox({ left: ir.left - hr.left, top: ir.top - hr.top, width, height })
  }, [])

  React.useLayoutEffect(() => {
    recomputeImgBox()
    const host = hostRef.current
    const img = imgRef.current
    if (!host || !img) return

    const ro = new ResizeObserver(() => recomputeImgBox())
    ro.observe(host)
    ro.observe(img)
    return () => ro.disconnect()
  }, [recomputeImgBox, dataUrl])

  const toRel = (clientX: number, clientY: number) => {
    const img = imgRef.current
    if (!img) return null
    const r = img.getBoundingClientRect()
    const x = clamp01((clientX - r.left) / Math.max(1, r.width))
    const y = clamp01((clientY - r.top) / Math.max(1, r.height))
    return { x, y }
  }

  const setFromPoints = (a: { x: number; y: number }, b: { x: number; y: number }) => {
    const x0 = Math.min(a.x, b.x)
    const y0 = Math.min(a.y, b.y)
    const x1 = Math.max(a.x, b.x)
    const y1 = Math.max(a.y, b.y)
    const w = Math.max(0, x1 - x0)
    const h = Math.max(0, y1 - y0)
    if (!(w > 0 && h > 0)) onSelChange(null)
    else onSelChange({ x: x0, y: y0, w, h })
  }

  const stopDrag = React.useCallback(() => {
    dragRef.current = null
    if (cleanupRef.current) {
      cleanupRef.current()
      cleanupRef.current = null
    }
  }, [])

  const minDragPx = 6

  const handleMove = React.useCallback(
    (clientX: number, clientY: number, pointerId: number) => {
      const d = dragRef.current
      if (!d || d.pointerId !== pointerId) return
      const p = toRel(clientX, clientY)
      if (!p) return

      // 不要在按下时就生成“一个固定大小的方块”。
      // 只有移动超过阈值后，才认为用户在框选。
      const imgW = Math.max(1, imgBox?.width || imgRef.current?.getBoundingClientRect().width || 1)
      const imgH = Math.max(1, imgBox?.height || imgRef.current?.getBoundingClientRect().height || 1)
      const dx = Math.abs(p.x - d.startX) * imgW
      const dy = Math.abs(p.y - d.startY) * imgH
      if (!d.moved && Math.max(dx, dy) < minDragPx) {
        return
      }

      if (!d.moved) d.moved = true
      setFromPoints({ x: d.startX, y: d.startY }, p)
    },
    [imgBox, setFromPoints],
  )

  return (
    <Box
      ref={hostRef}
      sx={{
        position: 'relative',
        width: '100%',
        // 底图区域固定高度：图片完整显示（contain），容器内部不再“自然撑高”。
        height: 'min(540px, 67.5vh)',
        minHeight: 360,
        flexShrink: 0,
        display: 'flex',
        alignItems: 'center',
        justifyContent: 'center',
        borderRadius: 3,
        overflow: 'hidden',
        bgcolor: 'background.paper',
        touchAction: 'none',
        userSelect: 'none',
      }}
      onPointerDown={(e) => {
        if (!dataUrl) return
        const p = toRel(e.clientX, e.clientY)
        if (!p) return

        // 避免在可滚动容器中拖拽时触发滚动/选中文本。
        e.preventDefault()

        stopDrag()
        dragRef.current = { pointerId: e.pointerId, startX: p.x, startY: p.y, moved: false }
        ;(e.currentTarget as any).setPointerCapture?.(e.pointerId)

        // 开始一次新的交互：先清空旧选区，避免“点一下就冒出方块”。
        onSelChange(null)

        // WebView 下 setPointerCapture 偶发不生效，这里加 window 级监听兜底。
        const onMove = (ev: PointerEvent) => {
          handleMove(ev.clientX, ev.clientY, ev.pointerId)
        }
        const onUp = (ev: PointerEvent) => {
          const d = dragRef.current
          if (!d || d.pointerId !== ev.pointerId) return
          stopDrag()
        }
        window.addEventListener('pointermove', onMove)
        window.addEventListener('pointerup', onUp)
        window.addEventListener('pointercancel', onUp)
        cleanupRef.current = () => {
          window.removeEventListener('pointermove', onMove)
          window.removeEventListener('pointerup', onUp)
          window.removeEventListener('pointercancel', onUp)
        }
      }}
      onPointerMove={(e) => {
        handleMove(e.clientX, e.clientY, e.pointerId)
      }}
      onPointerUp={(e) => {
        const d = dragRef.current
        if (!d || d.pointerId !== e.pointerId) return
        stopDrag()
        ;(e.currentTarget as any).releasePointerCapture?.(e.pointerId)
      }}
      onPointerCancel={() => {
        stopDrag()
      }}
    >
      <Box
        component="img"
        ref={imgRef}
        src={dataUrl}
        alt="编辑底图"
        onLoad={() => recomputeImgBox()}
        sx={{ display: 'block', maxWidth: '100%', maxHeight: '100%', width: 'auto', height: 'auto', background: '#fff' }}
      />
      {sel ? (
        <Box
          sx={{
            position: 'absolute',
            left: imgBox ? imgBox.left + sel.x * imgBox.width : `${sel.x * 100}%`,
            top: imgBox ? imgBox.top + sel.y * imgBox.height : `${sel.y * 100}%`,
            width: imgBox ? sel.w * imgBox.width : `${sel.w * 100}%`,
            height: imgBox ? sel.h * imgBox.height : `${sel.h * 100}%`,
            border: '2px solid rgba(201,100,66,0.95)',
            boxSizing: 'border-box',
            borderRadius: 0,
            background: 'rgba(201,100,66,0.10)',
            pointerEvents: 'none',
          }}
        />
      ) : null}
    </Box>
  )
}
