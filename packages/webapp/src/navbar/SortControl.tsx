import { useAppContext } from '../AppContext'
import { photosPath, searchPath } from '../routes'
import { Icon } from './Icon'

export function SortControl() {
  const app = useAppContext()
  const {route, page, pageQuery, loading, error, go} = app
  const showSort = !window.__homeGallery?.shareSession && (route.name === 'photos' || route.home && route.query)
  const order = pageQuery === route.query ? page.orderBy : undefined
  const sort = order ? order.key ? `${order.key} ${order.direction}` : 'custom' : ''
  function setSort(value: string) {
    const filter = route.query.slice(0, order?.start).trimEnd()
    const query = value ? [filter, `order by ${value}`].filter(Boolean).join(' ') : filter
    app.lastViewed.current = ''
    go(route.home && query ? searchPath(query) : photosPath(query))
  }
  if (!showSort) return null
  return <label className="icon sort-control" title="Sort by"><Icon name="sort" />
    <select aria-label="Sort by" value={sort} disabled={pageQuery !== route.query || loading || !!error}
      onChange={event => setSort(event.target.value)}>
      <option value="">Automatic</option>
      {sort === 'custom' && <option value="custom" disabled>Custom order</option>}
      <option value="date desc">Photo date · Newest first</option>
      <option value="date asc">Photo date · Oldest first</option>
      <option value="filename asc">File name · A to Z</option>
      <option value="filename desc">File name · Z to A</option>
      <option value="mtime desc">File modified · Newest first</option>
      <option value="mtime asc">File modified · Oldest first</option>
      <option value="ctime desc">File status changed · Newest first</option>
      <option value="ctime asc">File status changed · Oldest first</option>
    </select></label>
}
