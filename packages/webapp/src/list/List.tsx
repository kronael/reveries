import { useEffect, useMemo, useRef, useState } from 'react'
import { useAppContext } from '../AppContext'
import { fluent } from './fluent'
import { FluentList } from './FluentList'

export function List() {
  const {page, loading, error, reset, route, home, openPanel, panel} = useAppContext()
  const timer = useRef<ReturnType<typeof setTimeout> | null>(null)
  const [visible, setVisible] = useState(0)
  const [active, setActive] = useState(false)
  const [overview, setOverview] = useState(false)
  const [width, setWidth] = useState(0)
  const [jumped, setJumped] = useState({id: '', count: 0})
  const phone = window.innerWidth < 768
  useEffect(() => () => { if (timer.current) clearTimeout(timer.current) }, [])
  const rows = useMemo(() => fluent(page.items, {width: width || window.innerWidth,
    padding: phone ? 2 : 4, minHeight: phone ? 90 : 150, maxHeight: phone ? 150 : 260,
    maxPotraitHeight: phone ? 200 : 320}), [page.items, width, phone])
  function scrolling() {
    setActive(true)
    if (timer.current) clearTimeout(timer.current)
    timer.current = setTimeout(() => setActive(false), 1000)
  }
  function jump(offset: number) {
    setOverview(false)
    void reset(offset).then(next => next &&
      setJumped(({count}) => ({id: next.items[offset - next.offset]?.id || '', count: count + 1})))
  }
  const date = page.months ? page.items[visible]?.date.slice(0, 7) || '' : ''
  return <main className="stream">
    {error && <div role="alert">{error}
      <button onClick={() => void reset(page.offset)}>Retry search</button></div>}
    {loading && <p role="status" className="loading">Loading photos…</p>}
    {!loading && !error && !page.total && <div className="empty-state">
      <p>{route.query ? `No photos match ${route.query}.` : 'No photos yet.'}</p>
      {!(route.home && panel === 'search') && <button className="primary" onClick={() => {
        if (!route.query) void reset()
        else if (route.home) openPanel('search')
        else { openPanel(null); home() }
      }}>
        {!route.query ? 'Refresh' : route.home ? 'Edit search' : 'Clear search'}</button>}
    </div>}
    <FluentList key={jumped.count} jumped={jumped.id} rows={rows} onVisible={setVisible} onScroll={scrolling} onWidth={setWidth} />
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
