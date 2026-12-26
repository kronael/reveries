import { useEffect, useMemo, useRef, useState, type CSSProperties } from 'react'
import { useAppContext } from '../AppContext'
import { fluent } from './fluent'
import { stackItems } from './stacks'
import { FluentList } from './FluentList'
import { isTrashQuery } from '../routes'
import { formatMonth } from '../utils/format'

export function List() {
  const {page, loading, error, reset, route, home, openPanel, panel,
    selectMode, openStacks, setOpenStacks} = useAppContext()
  const timer = useRef<ReturnType<typeof setTimeout> | null>(null)
  const [visible, setVisible] = useState(0)
  const [active, setActive] = useState(false)
  const [overview, setOverview] = useState(false)
  const [width, setWidth] = useState(0)
  const [jumped, setJumped] = useState({id: '', count: 0})
  const [dragged, setDragged] = useState<number | null>(null)
  const phone = window.innerWidth < 768
  const user = window.__homeGallery?.user
  const trash = !!user?.admin && isTrashQuery(route.query)
  useEffect(() => () => { if (timer.current) clearTimeout(timer.current) }, [])
  const rows = useMemo(() => {
    const stacks = stackItems(page.items, selectMode ? 'all' : openStacks)
    return fluent(stacks.map(stack => stack.item), {width: width || window.innerWidth,
      padding: 2, minHeight: phone ? 90 : 150, maxHeight: phone ? 150 : 260, maxPotraitHeight: phone ? 200 : 320})
      .map(row => ({...row, columns: row.columns.map(cell =>
        ({...cell, index: stacks[cell.index].end, members: stacks[cell.index].members}))}))
  }, [page.items, width, phone, openStacks, selectMode])
  function scrolling() {
    setActive(true)
    if (timer.current) clearTimeout(timer.current)
    timer.current = setTimeout(() => setActive(false), 1000)
  }
  function jump(offset: number) {
    setOverview(false)
    return reset(offset).then(next => next &&
      setJumped(({count}) => ({id: next.items[offset - next.offset]?.id || '', count: count + 1})))
  }
  useEffect(() => {
    if (dragged === null) return
    const rest = setTimeout(() => void jump(dragged).finally(() =>
      setDragged(current => current === dragged ? null : current)), 150)
    return () => clearTimeout(rest)
  }, [dragged])
  const position = dragged ?? page.offset + visible
  const month = dragged !== null ? page.months?.filter(month => month.offset <= dragged).at(-1)?.month || ''
    : page.months ? page.items[visible]?.date.slice(0, 7) || '' : ''
  const date = formatMonth(month)
  return <main className="stream">
    {error && <div className="stream-error" role="alert">{error}
      <button onClick={() => void reset(page.offset)}>Retry search</button></div>}
    {loading && <p role="status" className="loading">Loading photos…</p>}
    {trash && !!user.trashDays && <p className="search-notice">
      Photos in Trash are deleted {user.trashDays} days after they are moved here.</p>}
    {page.notice && <p role="status" className="search-notice">{page.notice}</p>}
    {!loading && !error && !page.total && <div className="empty-state">
      <p>{trash ? 'Trash is empty.' : route.query ? route.home ? 'No photos found.' : `No photos match ${route.query}.` : 'No photos yet.'}</p>
      {!trash && !(route.home && panel === 'search') && <button className="primary" onClick={() => {
        if (!route.query) void reset()
        else if (route.home) openPanel('search')
        else { openPanel(null); home() }
      }}>
        {!route.query ? 'Refresh' : route.home ? 'Edit search' : 'Clear search'}</button>}
    </div>}
    <FluentList key={jumped.count} jumped={jumped.id} rows={rows}
      onOpen={members => setOpenStacks(new Set([...openStacks, ...members.map(item => item.id)]))}
      onVisible={setVisible} onScroll={scrolling} onWidth={setWidth} />
    {page.total > 1 && <input type="range" className={`fast-scroll ${active || dragged !== null ? 'active' : ''}`}
      aria-label="Scroll through photos" aria-valuetext={date || undefined} min="0" max={page.total - 1} value={position}
      onChange={event => { scrolling(); setDragged(Number(event.target.value)) }} />}
    {page.total > 0 && <div className={`scrubber ${active || overview || dragged !== null ? 'active' : ''}`}
      style={{'--at': overview ? 0.1 : position / Math.max(1, page.total - 1)} as CSSProperties}>
      <button className="date-pill" aria-label={`Browse dates: ${date}, ${position + 1} of ${page.total}`}
        aria-expanded={overview} onClick={() => setOverview(true)} onPointerMove={event => {
          if (event.buttons) setOverview(true)
        }}>{date || `${position + 1} / ${page.total}`}</button>
      {overview && <div className="date-overview" aria-label="Date overview">
        <button onClick={() => setOverview(false)}>Close dates</button>
        {page.months?.map(month => <button key={month.month} onClick={() => jump(month.offset)}>
          {formatMonth(month.month)}</button>)}
        {!page.months && <label>Photo position<input aria-label="Photo position" type="range" min="0"
          max={Math.max(0, page.total - 1)} defaultValue={page.offset + visible}
          onChange={event => jump(Number(event.target.value))} /></label>}
      </div>}
    </div>}
  </main>
}
