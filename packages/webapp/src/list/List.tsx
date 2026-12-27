import { useEffect, useMemo, useRef, useState } from 'react'
import { useAppContext } from '../AppContext'
import { rowsOf } from './rows'
import { stackItems } from './stacks'
import { FluentList } from './FluentList'
import { QuickScroll } from './QuickScroll'
import { useSeek } from './useSeek'
import { formatMonth } from '../utils/format'
import { isPersonQuery } from '../routes'

export function List() {
  const {page, loading, error, reset, route, home, openPanel, panel,
    selectMode, openStacks, setOpenStacks, go} = useAppContext()
  const timer = useRef<ReturnType<typeof setTimeout> | null>(null)
  const [visible, setVisible] = useState({first: 0, last: 0})
  const [active, setActive] = useState(false)
  const [{width, height}, setSize] = useState({width: 0, height: 0})
  const [held, setHeld] = useState<number | null>(null) // by the slider, until a hand moves the list
  const {jump, seek, dragging, seeking, missing} = useSeek({page, loading, error, reset})
  const phone = window.innerWidth < 768
  const user = window.__homeGallery?.user
  const trash = !!page.inTrash
  const gone = !route.home && isPersonQuery(route.query) // never an empty list with query text
  useEffect(() => () => { if (timer.current) clearTimeout(timer.current) }, [])
  const rows = useMemo(() => {
    const stacks = stackItems(page.items, selectMode ? 'all' : openStacks)
    return rowsOf(stacks.map(stack => stack.item), {width: width || window.innerWidth,
      padding: 2, minHeight: phone ? 90 : 150, maxHeight: phone ? 150 : 260, maxPortraitHeight: phone ? 200 : 320})
      .map(row => ({...row, columns: row.columns.map(cell =>
        ({...cell, index: stacks[cell.index].end, members: stacks[cell.index].members}))}))
  }, [page.items, width, phone, openStacks, selectMode])
  function scrolling() {
    setActive(true)
    if (timer.current) clearTimeout(timer.current)
    timer.current = setTimeout(() => setActive(false), 1500)
  }
  // Where the whole list is in view there is nothing to slide; the slider stays in the page, and so does its gutter.
  const fits = page.items.length === page.total && (rows.at(-1)?.top ?? 0) + (rows.at(-1)?.height ?? 0) <= height
  const atEnd = visible.first > 0 && page.offset + visible.last === page.total - 1 // thumb at the track's end
  const at = held ?? (atEnd ? page.total - 1 : page.offset + visible.first)
  // A list of one month would name it at every place, so it names the position.
  const month = (page.months?.length ?? 0) > 1
    ? page.months!.filter(month => month.offset <= at).at(-1)?.month : undefined
  const touched = (event: React.SyntheticEvent) =>
    event.type !== 'wheel' && (event.target as Element).closest('.quick-scroll') || setHeld(null)
  return <main className="stream" onWheel={touched} onTouchStart={touched} onPointerDown={touched}>
    {error && <div className="stream-error" role="alert">{error}
      <button onClick={() => void reset(page.offset)}>Retry search</button></div>}
    {loading && !seeking && <p role="status" className="loading">Loading photos…</p>}
    {trash && !!user?.trashDays && <p className="search-notice">
      Photos you move to Trash are deleted after {user.trashDays} days.</p>}
    {page.notice && <p role="status" className="search-notice">{page.notice}</p>}
    {!loading && !error && !page.total && <div className="empty-state">
      <p>{trash ? 'Trash is empty.' : gone ? 'This person was sorted anew.' : route.query ? route.home ? 'No photos found.' : `No photos match ${route.query}.` : 'No photos yet.'}</p>
      {!trash && !(route.home && panel === 'search') && <button className="primary" onClick={() => {
        if (gone) go('/browse/people')
        else if (!route.query) void reset()
        else if (route.home) openPanel('search')
        else { openPanel(null); home() }
      }}>
        {gone ? 'Back to People' : !route.query ? 'Refresh' : route.home ? 'Edit search' : 'Clear search'}</button>}
    </div>}
    <FluentList jump={jump} paused={dragging} rows={rows}
      onOpen={members => setOpenStacks(new Set([...openStacks, ...members.map(item => item.id)]))}
      onVisible={(first, last) => setVisible({first, last})} onScroll={scrolling} onSize={(width, height) => setSize({width, height})} />
    {missing && !error && <div className="stream-blank" aria-hidden="true">
      {Array.from({length: 60}, (_, index) => <span key={index} />)}</div>}
    {page.total > 1 && <QuickScroll hidden={fits} total={page.total} at={at} month={month && formatMonth(month)} months={page.months ?? []} active={active}
      onSeek={(at, dragging) => { setHeld(at); seek(at, dragging) }} />}
  </main>
}
