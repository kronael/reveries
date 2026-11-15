import { useEffect, useLayoutEffect, useRef } from 'react'
import { useAppContext } from '../AppContext'
import { isMotionAllowed, land, leave } from '../graphics/lifecycle'
import type { Item } from '../api/models'
import { getHigherPreviewUrl } from '../utils/preview'
import { formatDay, humanizeDuration } from '../utils/format'
import { VirtualScroll } from './VirtualScroll'
import type { IFluentRow } from './fluent'

function tileName(item: Item) {
  const date = formatDay(item.date)
  const tag = item.tags?.[0]
  return `Open ${item.type === 'video' ? 'video' : 'photo'}${date ? ` from ${date}` : ''}` +
    (tag ? `, tagged ${tag}` : '')
}

function Cell({item, width, height}: {item: Item, width: number, height: number}) {
  const {selected, selectMode, editable, toggle, openItem, reduceMotion} = useAppContext()
  const timer = useRef<ReturnType<typeof setTimeout> | null>(null)
  const pressed = useRef(false)
  useEffect(() => () => { if (timer.current) clearTimeout(timer.current) }, [])
  const cancel = () => { if (timer.current) clearTimeout(timer.current) }
  return <div className={`tile ${selected.has(item.id) ? 'selected' : ''}`}
    data-photo={item.id} style={{width, height, backgroundColor: item.color || 'var(--surface-2)'}}>
    <button aria-label={tileName(item)} aria-pressed={selectMode ? selected.has(item.id) : undefined}
      onPointerDown={event => {
        pressed.current = false
        if (event.pointerType === 'touch' && editable)
          timer.current = setTimeout(() => { pressed.current = true; toggle(item.id, true) }, 500)
      }} onPointerUp={cancel} onPointerCancel={cancel} onPointerMove={cancel}
      onClick={event => {
        if (pressed.current) { pressed.current = false; return }
        if (selectMode || event.shiftKey && editable) toggle(item.id, event.shiftKey)
        else {
          if (isMotionAllowed(reduceMotion)) leave([event.currentTarget.querySelector('img')!], `view:${item.id}`, 240)
          openItem(item.id)
        }
      }}>
      <img alt="" src={getHigherPreviewUrl(item.previews, Math.max(width, height) * devicePixelRatio) || undefined}
        data-id={item.id} width={width} height={height} loading="lazy" />
      {item.type === 'video' && <span className="video-badge">▶ {humanizeDuration(item.seconds || 0)}</span>}
    </button>
    {editable && <button className="select-tile" tabIndex={-1} aria-label={`Select ${item.id}`}
      aria-pressed={selected.has(item.id)} onClick={event => toggle(item.id, event.shiftKey)}>
      <svg width="24" height="24" viewBox="0 0 24 24" aria-hidden="true">
        <circle cx="12" cy="12" r="10" /><path d="m7 12 3.5 3.5L17 9" /></svg>
    </button>}
  </div>
}

export function FluentList({rows, onVisible, onScroll, onWidth}: {
  rows: IFluentRow[], onVisible?: (index: number) => void, onScroll?: () => void, onWidth?: (width: number) => void,
}) {
  const {page, loading, error, firstVisible, accepted, more, before, lastViewed, position, restoringPhoto,
    restoreFocus} = useAppContext()
  useLayoutEffect(() => land(accepted.current, id => document.querySelector<HTMLImageElement>(`[data-photo="${id}"] img`)),
    [page, accepted])
  return <VirtualScroll pending={restoringPhoto} items={rows} onScroll={onScroll} onWidth={onWidth} initial={{id: position?.photo || lastViewed.current, delta: position?.photoDelta || 0}} onVisible={(first, last) => {
    firstVisible.current = page.offset + first
    onVisible?.(first)
    restoreFocus()
    if (loading || error) return
    if (first < 10 && page.offset > 0) void before()
    else if (last >= page.items.length - 15) void more()
  }}>{row => <div className="photo-row">
    {row.columns.map(cell => <Cell key={cell.item.id} {...cell} />)}
  </div>}</VirtualScroll>
}
