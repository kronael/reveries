import { useEffect, type ReactNode } from 'react'
import { useAppContext } from '../AppContext'
import { playPath } from '../routes'
import { StatusStrip } from './StatusStrip'
import { Menu } from './Menu'
import { Icon } from './Icon'
import { formatDay, plural, queryLabel } from '../utils/format'

export function NavBar({children}: {children?: ReactNode}) {
  const {config, route, back, panel, openPanel, disabled, chrome,
    canSearch, selectMode, selected, setSelected, page, menu, setMenu, home, searchHome, title, hasPrevious, go, loading} = useAppContext()
  const index = route.viewer ? page.items.findIndex(item => item.id.startsWith(route.id)) : -1
  const caption = index < 0 ? '' : `${formatDay(page.items[index].date, config.format?.date)} · ` +
    `${(page.offset + index + 1).toLocaleString()} of ${page.total.toLocaleString()}`
  const count = route.name === 'photos' && !loading && page.total > 0 ? ` · ${plural(page.total, 'photo')}` : ''
  const text = route.shared ? 'Single photo' : route.viewer ? caption : route.home ? config.title :
    (title || (route.category ? '' : 'Photos')) + count
  useEffect(() => {
    const keydown = (event: KeyboardEvent) => {
      if (event.key === 'Escape' && (menu || panel || selectMode)) {
        if (menu) setMenu(false)
        else if (panel) openPanel(null, true)
        else openPanel(null)
        event.preventDefault()
        return
      }
      if (event.key !== '/' || !canSearch || selectMode || (event.target as HTMLElement)
        .closest('input, textarea, select, [contenteditable="true"]')) return
      event.preventDefault()
      if (panel !== 'search') searchHome()
      else document.querySelector<HTMLInputElement>('.search-form input')?.focus()
    }
    window.addEventListener('keydown', keydown)
    return () => window.removeEventListener('keydown', keydown)
  }, [panel, canSearch, selectMode, menu, searchHome])
  useEffect(() => {
    document.title = text && text !== config.title ? `${text} · ${config.title}` : config.title ?? ''
  }, [text, config.title])
  if (selectMode && panel === 'tag') return null
  return <header className={`gallery-bar ${route.viewer ? 'viewer-bar' : ''} ${route.viewer && !chrome ? 'chrome-hidden' : ''} ${route.home && route.query ? 'search-results-bar' : ''}`}>
    {!selectMode && !route.shared && (!route.home || hasPrevious || route.query) && !disabled('nav') && <>
      {(!route.home || hasPrevious) && <button className="icon" aria-label="Return" title="Return" onClick={back}><Icon name="back" /></button>}
      {(!route.home || route.query) && <button className="icon" aria-label="Home" title="Home" onClick={home}><Icon name="home" /></button>}
    </>}
    {!selectMode && <span className={`page-title ${route.viewer ? 'viewer-caption' : ''}`}>{text}</span>}
    {selectMode ? <div className="selection-actions">
      <span role="status">{selected.size} selected</span>
      <button disabled={!selected.size} onClick={() => openPanel('tag')}>Edit tags</button>
      <button onClick={() => setSelected(new Set(page.items.map(item => item.id)))}>Select all loaded</button>
      {selected.size > 0 && <button onClick={() => setSelected(new Set())}>Clear selection</button>}
      <button onClick={() => openPanel(null)}>Done</button>
    </div> : <>
      {canSearch && !route.query && <button className="icon" aria-label="Search" title="Search"
        aria-expanded={panel === 'search'} onClick={searchHome}><Icon name="search" /></button>}
      {!route.shared && !['map', 'play'].includes(route.name) && page.total > (route.viewer ? 1 : 0) && <button className="icon" aria-label="Play slideshow" title="Play slideshow"
        onClick={() => go(playPath(route.query), title || queryLabel(route.query))}><Icon name="play" /></button>}
      {route.name === 'play' ? children : !route.category && <Menu />}
    </>}
    {route.name !== 'play' && !route.home && !route.viewer && !route.category && !selectMode && <StatusStrip />}
  </header>
}
