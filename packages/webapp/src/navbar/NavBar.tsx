import { useEffect } from 'react'
import { useAppContext } from '../AppContext'
import { StatusStrip } from './StatusStrip'
import { Menu } from './Menu'

export function NavBar() {
  const {config, route, back, panel, openPanel, disabled, chrome,
    canSearch, selectMode, selected, setSelected, page, menu, setMenu, home, searchHome, title, hasPrevious} = useAppContext()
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
  return <header className={`gallery-bar ${route.viewer && !chrome ? 'chrome-hidden' : ''} ${route.home && route.query ? 'search-results-bar' : ''}`}>
    {!selectMode && !route.shared && (!route.home || hasPrevious || route.query) && !disabled('nav') && <>
      {(!route.home || hasPrevious) && <button className="home-mark" aria-label="Return" onClick={back}>←<span> Return</span></button>}
      {(!route.home || route.query) && <button onClick={home}>Home</button>}
    </>}
    {!selectMode && <span className="page-title">{route.shared ? '' : route.home ? config.title : title ||
      (route.category ? '' : route.viewer ? '' : 'Photos')}</span>}
    {route.shared && <span>Single photo</span>}
    {selectMode ? <div className="selection-actions">
      <span role="status">{selected.size} selected</span>
      <button disabled={!selected.size} onClick={() => openPanel('tag')}>Edit tags</button>
      <button onClick={() => setSelected(new Set(page.items.map(item => item.id)))}>Select all loaded</button>
      {selected.size > 0 && <button onClick={() => setSelected(new Set())}>Clear selection</button>}
      <button onClick={() => openPanel(null)}>Done</button>
    </div> : <>
      {canSearch && <button className="search-toggle" aria-label="Search"
        aria-expanded={panel === 'search'} onClick={searchHome}><svg width="28" height="28" viewBox="0 0 24 24" aria-hidden="true">
          <circle cx="10" cy="10" r="6" fill="none" stroke="currentColor" strokeWidth="2" />
          <path d="m15 15 5 5" stroke="currentColor" strokeWidth="2" />
        </svg></button>}
      {!route.category && <Menu />}
    </>}
    {!route.home && !route.viewer && !route.category && !selectMode && <StatusStrip />}
  </header>
}
