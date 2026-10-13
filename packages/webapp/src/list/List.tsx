import { useEffect, useMemo, useRef, useState } from 'react'
import { useAppContext } from '../AppContext'
import { useClientRect } from '../utils/useClientRect'
import { fluent } from './fluent'
import { FluentList } from './FluentList'

export function List() {
  const {page, loading, error, reset, route, home, openPanel, panel} = useAppContext()
  const ref = useRef<HTMLDivElement>(null)
  const timer = useRef<ReturnType<typeof setTimeout> | null>(null)
  const [visible, setVisible] = useState(0)
  const [active, setActive] = useState(false)
  const [overview, setOverview] = useState(false)
  const rect = useClientRect(ref)
  const phone = window.innerWidth < 768
  useEffect(() => () => { if (timer.current) clearTimeout(timer.current) }, [])
  const rows = useMemo(() => fluent(page.items, {width: rect?.width || window.innerWidth,
    padding: phone ? 2 : 4, minHeight: phone ? 90 : 150, maxHeight: phone ? 150 : 260,
    maxPotraitHeight: phone ? 200 : 320}), [page.items, rect?.width, phone])
  function scrolling() {
    setActive(true)
    if (timer.current) clearTimeout(timer.current)
    timer.current = setTimeout(() => setActive(false), 1000)
  }
  function jump(offset: number) {
    setOverview(false)
    void reset(offset)
  }
  const date = page.months ? page.items[visible]?.date.slice(0, 7) || '' : ''
  return <main ref={ref} className="stream">
    {error && <div role="alert">{error}
      <button onClick={() => void reset(page.offset)}>Retry search</button></div>}
    {loading && <p role="status" className="loading">Loading photos…</p>}
    {!loading && !error && !page.total && <div className="empty-state">
      <p>{route.query ? `No photos match ${route.query}.` : 'No photos yet.'}</p>
      {!(route.home && panel === 'search') && <button onClick={() => {
        if (route.query) { openPanel(null); home() }
        else void reset()
      }}>
        {route.query ? 'Clear search' : 'Refresh'}</button>}
    </div>}
    <FluentList rows={rows} onVisible={setVisible} onScroll={scrolling} />
    {page.total > 0 && <div className={`scrubber ${active || overview ? 'active' : ''}`}>
      <button className="date-pill" aria-label={`Browse dates: ${date}, ${page.offset + visible + 1} of ${page.total}`}
        aria-expanded={overview} onClick={() => setOverview(true)} onPointerMove={event => {
          if (event.buttons) setOverview(true)
        }}>{date || `${page.offset + visible + 1} / ${page.total}`}</button>
      {overview && <div className="date-overview" aria-label="Date overview">
        <button onClick={() => setOverview(false)}>Close dates</button>
        {page.months?.map(month => <button key={month.month} onClick={() => jump(month.offset)}>
          {month.month}</button>)}
        {!page.months && <label>Photo position<input aria-label="Photo position" type="range" min="0"
          max={Math.max(0, page.total - 1)} defaultValue={page.offset + visible}
          onChange={event => jump(Number(event.target.value))} /></label>}
      </div>}
    </div>}
  </main>
}
