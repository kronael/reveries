import { useRef, useState, type ReactElement } from 'react'

interface Point { x: number, y: number }
interface Props {
  childWidth: number
  childHeight: number
  onSwipe: (direction: 'left' | 'right' | 'up' | 'down') => void
  onZoom: (zoom: number) => void
  children: ReactElement
}

export function Zoomable({childWidth, childHeight, onSwipe, onZoom, children}: Props) {
  const ref = useRef<HTMLDivElement>(null)
  const pointerType = useRef('')
  const pinched = useRef(false)
  const tap = useRef({x: 0, y: 0, time: 0})
  const points = useRef(new Map<number, Point>())
  const start = useRef({x: 0, y: 0, time: 0, scale: 1, distance: 0, dx: 0, dy: 0})
  const [transform, setTransform] = useState({scale: 1, x: 0, y: 0})
  const current = useRef(transform)
  function update(scale: number, x: number, y: number) {
    const box = ref.current!.getBoundingClientRect()
    scale = Math.min(10, Math.max(1, scale))
    const fit = Math.min(box.width / childWidth, box.height / childHeight)
    const maxX = Math.max(0, (childWidth * fit * scale - box.width) / 2)
    const maxY = Math.max(0, (childHeight * fit * scale - box.height) / 2)
    current.current = {scale, x: Math.max(-maxX, Math.min(maxX, x)),
      y: Math.max(-maxY, Math.min(maxY, y))}
    setTransform(current.current)
    onZoom(scale)
  }
  function distance() {
    const [a, b] = Array.from(points.current.values())
    return b ? Math.hypot(a.x - b.x, a.y - b.y) : 0
  }
  return <div onDragStart={event => event.preventDefault()} ref={ref} className="zoomable" onDoubleClick={event => {
    if (pointerType.current === 'touch') return
    const box = event.currentTarget.getBoundingClientRect()
    const scale = current.current.scale > 1.5 ? 1 : 4
    update(scale, (box.width / 2 - (event.clientX - box.left)) * scale,
      (box.height / 2 - (event.clientY - box.top)) * scale)
  }} onWheel={event => {
    if (current.current.scale === 1 && !event.shiftKey) {
      if (event.deltaY > 0 && !event.ctrlKey) onSwipe('up')
      return
    }
    update(Math.min(5, current.current.scale * (event.deltaY > 0 ? .8 : 1.2)),
      current.current.x, current.current.y)
  }} onPointerDown={event => {
    pointerType.current = event.pointerType
    event.currentTarget.setPointerCapture(event.pointerId)
    points.current.set(event.pointerId, {x: event.clientX, y: event.clientY})
    if (points.current.size > 1) pinched.current = true
    start.current = {x: event.clientX, y: event.clientY, time: performance.now(),
      scale: current.current.scale, distance: distance(),
      dx: current.current.x, dy: current.current.y}
  }} onPointerMove={event => {
    if (!points.current.has(event.pointerId)) return
    points.current.set(event.pointerId, {x: event.clientX, y: event.clientY})
    const initial = start.current
    if (points.current.size > 1 && initial.distance)
      update(initial.scale * distance() / initial.distance, initial.dx, initial.dy)
    else if (current.current.scale > 1)
      update(current.current.scale, initial.dx + event.clientX - initial.x,
        initial.dy + event.clientY - initial.y)
  }} onPointerUp={event => {
    const initial = start.current
    if (points.current.size === 1 && !pinched.current && current.current.scale === 1) {
      const dx = event.clientX - initial.x
      const dy = event.clientY - initial.y
      const fast = performance.now() - initial.time < 700
      if (fast && Math.abs(dx) > 40 && Math.abs(dx) > Math.abs(dy) * 1.5)
        onSwipe(dx < 0 ? 'left' : 'right')
      else if (fast && Math.abs(dy) > 40 && Math.abs(dy) > Math.abs(dx) * 1.5)
        onSwipe(dy < 0 ? 'up' : 'down')
    }
    if (event.pointerType === 'touch' && points.current.size === 1 && !pinched.current &&
      Math.hypot(event.clientX - initial.x, event.clientY - initial.y) < 10) {
      if (performance.now() - tap.current.time < 400 &&
        Math.hypot(event.clientX - tap.current.x, event.clientY - tap.current.y) < 20)
        update(current.current.scale > 1.5 ? 1 : 4, 0, 0)
      tap.current = {x: event.clientX, y: event.clientY, time: performance.now()}
    }
    points.current.delete(event.pointerId)
    if (!points.current.size) pinched.current = false
    const remaining = Array.from(points.current.values())[0]
    if (remaining) start.current = {...initial, x: remaining.x, y: remaining.y,
      scale: current.current.scale, distance: 0, dx: current.current.x, dy: current.current.y}
  }} onPointerCancel={() => { points.current.clear(); pinched.current = false; tap.current.time = 0 }}>
    <div className="zoomable-image" style={{transform:
      `translate(${transform.x}px, ${transform.y}px) scale(${transform.scale})`}}>{children}</div>
  </div>
}
