import { useEffect, type ReactNode } from 'react'
import { useAppContext } from '../AppContext'
import { playPath } from '../routes'
import { StatusStrip } from './StatusStrip'
import { Menu } from './Menu'
import { Icon } from './Icon'
import { formatDay, queryLabel } from '../utils/format'

export function NavBar({children}: {children?: ReactNode}) {
  const {config, route, back, panel, openPanel, disabled, chrome,
    canSearch, selectMode, selected, setSelected, page, menu, setMenu, home, searchHome, title, hasPrevious, go} = useAppContext()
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
  if (selectMode && panel === 'tag') return null
  const index = route.viewer ? page.items.findIndex(item => item.id.startsWith(route.id)) : -1
  const caption = index < 0 ? '' : `${formatDay(page.items[index].date, config.format?.date)} · ` +
    `${(page.offset + index + 1).toLocaleString()} of ${page.total.toLocaleString()}`
  return <header className={`gallery-bar ${route.viewer ? 'viewer-bar' : ''} ${route.viewer && !chrome ? 'chrome-hidden' : ''} ${route.home && route.query ? 'search-results-bar' : ''}`}>
    {!selectMode && !route.shared && (!route.home || hasPrevious || route.query) && !disabled('nav') && <>
      {(!route.home || hasPrevious) && <button className="icon" aria-label="Return" onClick={back}><Icon name="back" /></button>}
      {(!route.home || route.query) && <button className="icon" aria-label="Home" onClick={home}><Icon name="home" /></button>}
    </>}
    {!selectMode && <span className={`page-title ${route.viewer ? 'viewer-caption' : ''}`}>{route.shared ? 'Single photo' :
      route.viewer ? caption : route.home ? config.title : title || (route.category ? '' : 'Photos')}</span>}
    {selectMode ? <div className="selection-actions">
      <span role="status">{selected.size} selected</span>
      <button disabled={!selected.size} onClick={() => openPanel('tag')}>Edit tags</button>
      <button onClick={() => setSelected(new Set(page.items.map(item => item.id)))}>Select all loaded</button>
      {selected.size > 0 && <button onClick={() => setSelected(new Set())}>Clear selection</button>}
      <button onClick={() => openPanel(null)}>Done</button>
    </div> : <>
      {canSearch && !route.query && <button className="icon" aria-label="Search"
        aria-expanded={panel === 'search'} onClick={searchHome}><Icon name="search" /></button>}
      {!route.shared && !['map', 'play'].includes(route.name) && (!route.viewer || page.total > 1) && <button className="icon" aria-label="Play slideshow"
        onClick={() => go(playPath(route.query), title || queryLabel(route.query))}><Icon name="play" /></button>}
      {route.name === 'play' ? children : !route.category && <Menu />}
    </>}
    {route.name !== 'play' && !route.home && !route.viewer && !route.category && !selectMode && <StatusStrip />}
  </header>
}
