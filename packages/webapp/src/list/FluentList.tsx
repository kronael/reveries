import { useEffect, useRef } from 'react'
import { useAppContext } from '../AppContext'
import type { Item } from '../api/models'
import { getHigherPreviewUrl } from '../utils/preview'
import { formatDay, formatDayTime, humanizeDuration, tagName } from '../utils/format'
import { VirtualScroll } from './VirtualScroll'

function tileName(item: Item) {
  const date = formatDay(item.date)
  const tag = item.tags?.[0]
  return `Open ${item.type === 'video' ? 'video' : 'photo'}${date ? ` from ${date}` : ''}` +
    (tag ? `, tagged ${tagName(tag)}` : '')
}

type StackCell = {item: Item, members: Item[], index: number, width: number, height: number}

function Cell({item, members, width, height, onOpen}: StackCell & {onOpen: (members: Item[]) => void}) {
  const {selected, selectMode, editable, toggle, openItem} = useAppContext()
  const timer = useRef<ReturnType<typeof setTimeout> | null>(null)
  const pressed = useRef(false)
  useEffect(() => () => { if (timer.current) clearTimeout(timer.current) }, [])
  const cancel = () => { if (timer.current) clearTimeout(timer.current) }
  return <div className={`tile ${selected.has(item.id) ? 'selected' : ''}`}
    data-photo={item.id} data-stack={members.map(item => item.id).join(' ')}
    style={{width, height, backgroundColor: item.color || 'var(--surface-2)'}}>
    <button aria-label={tileName(item)} aria-pressed={selectMode ? selected.has(item.id) : undefined}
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
        data-id={item.id} width={width} height={height} loading="lazy" />
      {item.type === 'video' && <span className="video-badge">▶ {humanizeDuration(item.seconds || 0)}</span>}
    </button>
    {editable && <button className="select-tile" tabIndex={-1} aria-label={`Select ${item.type === 'video' ? 'video' : 'photo'} from ${formatDayTime(item.date)}`}
      aria-pressed={selected.has(item.id)} onClick={event => toggle(item.id, event.shiftKey)}>
      <svg width="24" height="24" viewBox="0 0 24 24" aria-hidden="true">
        <circle cx="12" cy="12" r="10" /><path d="m7 12 3.5 3.5L17 9" /></svg>
    </button>}
    {members.length > 1 && <button className="stack-count" aria-label={`Show all ${members.length} similar photos`}
      onClick={() => onOpen(members)}>{members.length}</button>}
  </div>
}

export function FluentList({rows, jump, paused, onOpen, onVisible, onScroll, onSize}: {
  rows: {top: number, height: number, columns: StackCell[]}[], jump: {id: string, count: number},
  paused: boolean, onOpen: (members: Item[]) => void, onVisible: (first: number, last: number) => void,
  onScroll: () => void, onSize: (width: number, height: number) => void,
}) {
  const {page, loading, error, firstVisible, more, before, lastViewed, position, restoringPhoto,
    restoreFocus} = useAppContext()
  return <VirtualScroll pending={restoringPhoto} items={rows} onScroll={onScroll} onSize={onSize}
    jump={jump} initial={{id: position?.photo || lastViewed.current, delta: position?.photoDelta || 0}}
    onVisible={(first, last) => {
      firstVisible.current = page.offset + first
      onVisible(first, last)
      restoreFocus()
      // A drag chooses its own pages.
      if (loading || error || paused) return
      if (first < 10 && page.offset > 0) void before()
      else if (last >= page.items.length - 15) void more()
    }}>
    {row => <div className="photo-row">
      {row.columns.map(cell => <Cell key={cell.item.id} {...cell} onOpen={onOpen} />)}
    </div>}
  </VirtualScroll>
}
