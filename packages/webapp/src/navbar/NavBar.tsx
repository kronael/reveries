import { useEffect, type ReactNode } from 'react'
import { useAppContext } from '../AppContext'
import { canPlay } from '../keys'
import { photosPath, playPath, searchPath } from '../routes'
import { StatusStrip } from './StatusStrip'
import { Menu } from './Menu'
import { Icon } from './Icon'
import { countLabel, formatDay } from '../utils/format'
import { sameMoment } from '../list/moments'

export function NavBar({children}: {children?: ReactNode}) {
  const app = useAppContext()
  const {config, route, panel, openPanel, disabled, chrome,
    canSearch, selectMode, moved, selected, setSelected, page, pageQuery, error,
    index, home, searchHome, go, loading} = app
  const caption = index < 0 ? '' : `${formatDay(page.items[index].date, config.format?.date)} · ` +
    `${(page.offset + index + 1).toLocaleString()} of ${page.total.toLocaleString()}`
  const count = route.name === 'photos' && !loading && page.total > 0 ? ` · ${countLabel(page)}` : ''
  const text = route.viewer ? caption : route.home ? config.title :
    route.name === 'plugin-status' ? 'Plugins' : route.name === 'similar' ? 'Similar' : route.category ? '' : page.title + count
  useEffect(() => {
    document.title = text && text !== config.title ? `${text} · ${config.title}` : config.title ?? ''
  }, [text, config.title])
  const showSort = !window.__homeGallery?.shareSession && (route.name === 'photos' || route.home && route.query)
  const order = pageQuery === route.query ? page.orderBy : undefined
  const sort = order ? order.key ? `${order.key} ${order.direction}` : 'custom' : ''
  function setSort(value: string) {
    const filter = route.query.slice(0, order?.start).trimEnd()
    const query = value ? [filter, `order by ${value}`].filter(Boolean).join(' ') : filter
    app.lastViewed.current = ''
    go(route.home && query ? searchPath(query) : photosPath(query))
  }
  if (selectMode && (panel === 'tag' || panel === 'move')) return null
  return <header className={`gallery-bar ${route.category && !text ? 'in-tabs' : ''} ${route.viewer ? 'viewer-bar' : ''} ${route.viewer && !chrome ? 'chrome-hidden' : ''} ${route.home && route.query ? 'search-results-bar' : ''} ${route.name === 'play' ? 'play-bar' : ''}`}>
    {!selectMode && (!route.home || route.query) && !disabled('nav') &&
      <button className="icon in-tabs" aria-label="Home" title="Home" onClick={home}><Icon name="home" /></button>}
    {!selectMode && <span className={`page-title ${route.viewer ? 'viewer-caption' : ''}`}>{text}</span>}
    {selectMode ? <div className="selection-actions">
      <span role="status">{!selected.size && moved || `${selected.size} selected`}</span>
      <button disabled={!selected.size} onClick={() => openPanel('tag')}>Edit tags</button>
      {window.__homeGallery?.user?.move && <button disabled={!selected.size} onClick={() => openPanel('move', true)}>Move</button>}
      {selected.size > 0 && config.sources?.some(source => source.downloadable) &&
        <form method="post" action="api/zip">
          {[...selected].map(id => <input key={id} type="hidden" name="id" value={id} />)}
          <button type="submit">Download</button></form>}
      {selected.size > 0 && <button onClick={() => setSelected(sameMoment(page.items, selected))}>Same moment</button>}
      {selected.size > 0 ? <button onClick={() => setSelected(new Set())}>Clear selection</button> :
        <button onClick={() => setSelected(new Set(page.items.map(item => item.id)))}>Select all loaded</button>}
      <button onClick={() => openPanel(null)}>Done</button>
    </div> : <>
      {showSort && <label className="icon sort-control" title="Sort by"><Icon name="sort" />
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
      </select></label>}
      {route.name === 'similar' && <button onClick={() =>
        go(photosPath([route.category, route.query].filter(Boolean).join(' ')))}>List</button>}
      {canSearch && !route.query && <button className="icon in-tabs" aria-label="Search" title="Search"
        aria-expanded={panel === 'search'} onClick={searchHome}><Icon name="search" /></button>}
      {canPlay(app) && <button className="icon" aria-label="Play slideshow" title="Play slideshow"
        onClick={() => go(playPath(route.query))}><Icon name="play" /></button>}
      {route.name === 'play' ? children : !route.category && !route.viewer && route.name !== 'plugin-status' && <Menu place="bar" />}
      {(route.viewer || route.name === 'play') && <button className="icon help-button" aria-label="Shortcuts" title="Shortcuts"
        aria-expanded={panel === 'help'} onClick={() => openPanel('help', true)}>?</button>}
    </>}
    {route.name !== 'play' && route.name !== 'plugin-status' && !route.home && !route.viewer && !route.category && !selectMode && <StatusStrip />}
  </header>
}
