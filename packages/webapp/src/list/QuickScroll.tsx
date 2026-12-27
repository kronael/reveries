import { useRef, useState, type CSSProperties } from 'react'
import { useClientRect } from '../utils/useClientRect'

const touch = 44
const between = (value: number, high: number) => Math.max(0, Math.min(high, value))

/** The slider of a photo list. onSeek goes to a position; dragging says that more follow. */
export function QuickScroll({total, at, month, months, active, hidden, onSeek}: {
  total: number, at: number, month: string | undefined, months: {month: string, offset: number}[], active: boolean,
  hidden: boolean,
  onSeek: (at: number, dragging: boolean) => void,
}) {
  const ref = useRef<HTMLDivElement>(null)
  const last = total - 1
  const height = (useClientRect(ref)?.height ?? 0) - touch
  const [dragged, setDragged] = useState<number | null>(null)
  const grab = useRef({below: 0, moved: false}) // how far below the thumb's middle the finger holds it
  // A year is labelled where it begins, when there is room below the label above.
  let below = -Infinity
  const years = months.map(({month, offset}) => ({year: month.slice(0, 4), offset}))
    .filter(({year}, index, all) => all[index - 1]?.year !== year)
    .filter(({offset}) => offset / last * height >= below + 24 && (below = offset / last * height, true))
  const place = (offset: number) => ({'--at': offset / last}) as CSSProperties

  function seek(y: number) {
    const box = ref.current!.getBoundingClientRect()
    const offset = Math.round(between((y - grab.current.below - box.top - touch / 2) / (box.height - touch), 1) * last)
    if (offset === dragged) return
    grab.current.moved = true
    setDragged(offset)
    onSeek(offset, true)
  }
  // A cancelled touch has no place of its own, so the last one dragged to is kept.
  function release() {
    if (dragged !== null && grab.current.moved) onSeek(dragged, false)
    setDragged(null)
  }
  const shown = dragged ?? at
  const position = (shown + 1).toLocaleString()
  return <div hidden={hidden} className={`quick-scroll ${active ? 'active' : ''} ${dragged === null ? '' : 'dragging'}`}
    onWheel={event => event.currentTarget.closest('.stream')!.querySelector('.stream-scroll')!.scrollBy(0, event.deltaY)}>
    <div ref={ref} className="quick-track"
      onPointerDown={event => {
        if (event.button) return
        event.preventDefault()
        event.currentTarget.setPointerCapture(event.pointerId)
        // A thumb that is held stays put until it moves; a click on the track goes there.
        const thumb = (event.target as Element).closest('.quick-thumb')?.getBoundingClientRect()
        grab.current = {below: thumb ? event.clientY - thumb.top - thumb.height / 2 : 0, moved: false}
        if (thumb) setDragged(shown)
        else seek(event.clientY)
      }}
      onPointerMove={event => { if (dragged !== null) seek(event.clientY) }}
      onPointerUp={release} onPointerCancel={release}>
      <input type="range" aria-label="Scroll through photos" min={1} max={total} value={shown + 1}
        aria-valuetext={`${month ? `${month}, ` : ''}${position} of ${total.toLocaleString()}`}
        onChange={event => onSeek(Number(event.target.value) - 1, false)}
        onKeyDown={event => {
          // A browser takes these two the other way round on an upright slider.
          const step = event.key === 'PageDown' ? 1 : event.key === 'PageUp' ? -1 : 0
          if (!step) return
          event.preventDefault()
          onSeek(between(shown + step * Math.ceil(total / 10), last), false)
        }} />
      {/* One year alone tells nothing that the label does not. */}
      {years.length > 1 && years.filter(year => Math.abs(year.offset - shown) / last * height > 22).map(year =>
        <span key={year.year} className="quick-year" style={place(year.offset)} aria-hidden="true">{year.year}</span>)}
      <span className="quick-thumb" style={place(shown)}>
        <span className="quick-label" aria-hidden="true">{month ?? `${position} / ${total.toLocaleString()}`}</span>
      </span>
    </div>
  </div>
}
