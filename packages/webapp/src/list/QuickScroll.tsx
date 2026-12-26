import { useLayoutEffect, useRef, useState, type CSSProperties } from 'react'
import { useClientRect } from '../utils/useClientRect'

const touch = 44
const between = (value: number, high: number) => Math.max(0, Math.min(high, value))

/** The slider of a photo list. onSeek goes to a position; dragging says that more follow. */
export function QuickScroll({total, at, label, months, active, onSeek}: {
  total: number, at: number, label: string, months: {month: string, offset: number}[], active: boolean,
  onSeek: (at: number, dragging: boolean) => void,
}) {
  const ref = useRef<HTMLDivElement>(null)
  const last = total - 1
  const height = (useClientRect(ref)?.height ?? 0) - touch
  const [dragged, setDragged] = useState<number | null>(null)
  // On a touch screen only the thumb takes taps until it is used; then the track does too.
  const [used, setUsed] = useState(false)

  useLayoutEffect(() => {
    if (!used || active || dragged !== null) return
    const rest = setTimeout(() => setUsed(false), 2000)
    return () => clearTimeout(rest)
  }, [used, active, dragged, at])
  // A year is labelled where it begins, when there is room below the label above.
  let below = -Infinity
  const years = months.map(({month, offset}) => ({year: month.slice(0, 4), offset}))
    .filter(({year}, index, all) => all[index - 1]?.year !== year)
    .filter(({offset}) => offset / last * height >= below + 24 && (below = offset / last * height, true))
  const place = (offset: number) => ({'--at': offset / last}) as CSSProperties

  function seek(y: number) {
    const box = ref.current!.getBoundingClientRect()
    const offset = Math.round(between((y - box.top - touch / 2) / (box.height - touch), 1) * last)
    setDragged(offset)
    onSeek(offset, true)
  }
  // A cancelled touch has no place of its own, so the last one dragged to is kept.
  const release = () => { if (dragged !== null) { onSeek(dragged, false); setDragged(null) } }
  const step = Math.ceil(total / 100), page = Math.ceil(total / 10) // of an arrow and of a page key
  const moves: Record<string, number> = {ArrowUp: -step, ArrowDown: step, PageUp: -page, PageDown: page,
    Home: -total, End: total}
  const shown = dragged ?? at
  return <div className={`quick-scroll ${active ? 'active' : ''} ${dragged === null ? '' : 'dragging'} ${used ? 'used' : ''}`}>
    <div ref={ref} className="quick-track" role="slider" tabIndex={0} aria-label="Scroll through photos"
      aria-orientation="vertical" aria-valuemin={1} aria-valuemax={total} aria-valuenow={shown + 1}
      aria-valuetext={`${label}, ${(shown + 1).toLocaleString()} of ${total.toLocaleString()}`}
      onPointerDown={event => {
        if (event.button) return
        event.preventDefault()
        event.currentTarget.setPointerCapture(event.pointerId)
        setUsed(true)
        seek(event.clientY)
      }}
      onPointerMove={event => { if (dragged !== null) seek(event.clientY) }}
      onPointerUp={release} onPointerCancel={release}
      onKeyDown={event => {
        if (!(event.key in moves)) return
        event.preventDefault()
        onSeek(between(shown + moves[event.key], last), false)
      }}>
      {years.filter(year => Math.abs(year.offset - shown) / last * height > 22).map(year =>
        <span key={year.year} className="quick-year" style={place(year.offset)} aria-hidden="true">{year.year}</span>)}
      <span className="quick-thumb" style={place(shown)}>
        <span className="quick-label" aria-hidden="true">{label}</span>
      </span>
    </div>
  </div>
}
