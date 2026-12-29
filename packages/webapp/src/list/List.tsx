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
  const {page, loading, error, reset, route, openPanel, panel,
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
  const missingPerson = !route.search && isPersonQuery(route.query)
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
  const fits = page.items.length === page.total && (rows.at(-1)?.top ?? 0) + (rows.at(-1)?.height ?? 0) <= height
  const atEnd = visible.first > 0 && page.offset + visible.last === page.total - 1 // thumb at the track's end
  const at = held ?? (atEnd ? page.total - 1 : page.offset + visible.first)
  // A list of one month would name it at every place, so it names the position.
  const month = (page.months?.length ?? 0) > 1
    ? page.months!.filter(month => month.offset <= at).at(-1)?.month : undefined
  function releaseSlider(event: React.SyntheticEvent) {
    if (event.type === 'wheel' || !(event.target as Element).closest('.quick-scroll')) setHeld(null)
  }
  return <main className="stream" onWheel={releaseSlider} onTouchStart={releaseSlider} onPointerDown={releaseSlider}>
    {error && <div className="stream-error" role="alert">{error}
      <button onClick={() => void reset(page.offset)}>Retry</button></div>}
    {loading && !seeking && <p role="status" className="loading">Loading photos…</p>}
    {trash && !!user?.trashDays && <p className="search-notice">
      Photos here are deleted after {user.trashDays} days. To keep one, select it and move it to a folder.</p>}
    {page.notice && <p role="status" className="search-notice">{page.notice}</p>}
    {!loading && !error && !page.total && <div className="empty-state">
      <p>{trash ? 'Trash is empty.' : missingPerson ? 'The gallery sorted the faces again. Look for this person in People.' : route.query ? route.search ? 'No photos found.' : 'There are no photos here.' : 'No photos yet.'}</p>
      {!trash && !(route.search && panel === 'search') && <button className="primary" onClick={() => {
        if (missingPerson) go('/browse/people')
        else if (!route.query) void reset()
        else if (route.search) openPanel('search')
        else { openPanel(null); go('/photos') }
      }}>
        {missingPerson ? 'Back to People' : !route.query ? 'Refresh' : route.search ? 'Edit search' : 'Back to Photos'}</button>}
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
