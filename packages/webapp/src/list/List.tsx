import { useMemo, useRef } from 'react'
import { useAppContext } from '../AppContext'
import { useClientRect } from '../utils/useClientRect'
import { fluent } from './fluent'
import { FluentList } from './FluentList'

export function List() {
  const {page, loading, error, reset, route, submit} = useAppContext()
  const ref = useRef<HTMLDivElement>(null)
  const rect = useClientRect(ref)
  const phone = window.innerWidth < 768
  const rows = useMemo(() => fluent(page.items, {width: rect?.width || window.innerWidth,
    padding: phone ? 2 : 4, minHeight: phone ? 90 : 150, maxHeight: phone ? 150 : 260,
    maxPotraitHeight: phone ? 200 : 320}), [page.items, rect?.width, phone])
  return <main ref={ref} className="stream">
    {error && <div role="alert">{error} <button onClick={() => void reset(page.offset)}>Retry search</button></div>}
    {loading && <p role="status" className="loading">Loading photos…</p>}
    {!loading && !error && !page.total && <div className="empty-state">
      <p>{route.query ? `No photos match ${route.query}.` : 'No photos yet.'}</p>
      <button onClick={() => route.query ? submit('') : void reset()}>{route.query ? 'Clear search' : 'Refresh'}</button>
    </div>}
    <FluentList rows={rows} />
    {page.total > 0 && <div className="scrubber">
      <label>Position <select aria-label="Jump to date" value="" onChange={event => void reset(Number(event.target.value))}>
        <option value="">{page.offset + 1} / {page.total}</option>
        {page.months?.map(month => <option key={month.month} value={month.offset}>{month.month}</option>)}
      </select></label>
      {!page.months && <input aria-label="Photo position" type="range" min="0" max={Math.max(0, page.total - 1)}
        defaultValue={page.offset} onChange={event => void reset(Number(event.target.value))} />}
    </div>}
  </main>
}
