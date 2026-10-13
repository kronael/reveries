import { useEffect, useRef } from 'react'
import { useAppContext } from '../AppContext'
import type { Item } from '../api/models'
import { getHigherPreviewUrl } from '../utils/preview'
import { humanizeDuration } from '../utils/format'
import { VirtualScroll } from './VirtualScroll'
import type { IFluentRow } from './fluent'

function Cell({item, width, height}: {item: Item, width: number, height: number}) {
  const {selected, selectMode, editable, toggle, openItem} = useAppContext()
  const timer = useRef<ReturnType<typeof setTimeout> | null>(null)
  const pressed = useRef(false)
  useEffect(() => () => { if (timer.current) clearTimeout(timer.current) }, [])
  const cancel = () => { if (timer.current) clearTimeout(timer.current) }
  return <div className={`tile ${selected.has(item.id) ? 'selected' : ''}`}
    style={{width, height, backgroundColor: item.color || 'var(--surface-2)'}}>
    <button aria-label={`Open ${item.date} ${item.id}`} aria-pressed={selectMode ? selected.has(item.id) : undefined}
      onPointerDown={event => {
        pressed.current = false
        if (event.pointerType === 'touch' && editable)
          timer.current = setTimeout(() => { pressed.current = true; toggle(item.id, true) }, 500)
      }} onPointerUp={cancel} onPointerCancel={cancel} onPointerMove={cancel}
      onClick={event => {
        if (pressed.current) { pressed.current = false; return }
        if (selectMode || event.shiftKey && editable) toggle(item.id, event.shiftKey)
        else openItem(item.id)
      }}>
      <img alt="" src={getHigherPreviewUrl(item.previews, Math.max(width, height) * devicePixelRatio) || undefined}
        width={width} height={height} loading="lazy" />
      {item.type === 'video' && <span className="video-badge">▶ {humanizeDuration(item.seconds || 0)}</span>}
    </button>
    {editable && <button className="select-tile" aria-label={`Select ${item.id}`}
      aria-pressed={selected.has(item.id)} onClick={event => toggle(item.id, event.shiftKey)}>
      {selected.has(item.id) ? '●' : '○'}
    </button>}
  </div>
}

export function FluentList({rows, onVisible, onScroll}: {
  rows: IFluentRow[], onVisible?: (index: number) => void, onScroll?: () => void,
}) {
  const {page, loading, error, firstVisible, more, before, lastViewed} = useAppContext()
  return <VirtualScroll items={rows} onScroll={onScroll} lastId={lastViewed.current} onVisible={(first, last) => {
    firstVisible.current = page.offset + first
    onVisible?.(first)
    if (loading || error) return
    if (first < 10 && page.offset > 0) void before()
    else if (last >= page.items.length - 15) void more()
  }}>{row => <div className="photo-row">
    {row.columns.map(cell => <Cell key={cell.item.id} {...cell} />)}
  </div>}</VirtualScroll>
}
