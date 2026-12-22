import { useEffect, type ReactNode } from 'react'
import { useAppContext } from '../AppContext'
import { canPlay } from '../keys'
import { playPath } from '../routes'
import { StatusStrip } from './StatusStrip'
import { Menu } from './Menu'
import { Icon } from './Icon'
import { countLabel, formatDay } from '../utils/format'

export function NavBar({children}: {children?: ReactNode}) {
  const app = useAppContext()
  const {config, route, panel, openPanel, disabled, chrome,
    canSearch, selectMode, selected, setSelected, page, index, home, searchHome, go, loading} = app
  const caption = index < 0 ? '' : `${formatDay(page.items[index].date, config.format?.date)} · ` +
    `${(page.offset + index + 1).toLocaleString()} of ${page.total.toLocaleString()}`
  const count = route.name === 'photos' && !loading && page.total > 0 ? ` · ${countLabel(page)}` : ''
  const text = route.shared ? 'Single photo' : route.viewer ? caption : route.home ? config.title :
    route.name === 'plugin-status' ? 'Plugins' : route.category ? '' : page.title + count
  useEffect(() => {
    document.title = text && text !== config.title ? `${text} · ${config.title}` : config.title ?? ''
  }, [text, config.title])
  if (selectMode && panel === 'tag') return null
  return <header className={`gallery-bar ${route.viewer ? 'viewer-bar' : ''} ${route.viewer && !chrome ? 'chrome-hidden' : ''} ${route.home && route.query ? 'search-results-bar' : ''} ${route.name === 'play' ? 'play-bar' : ''}`}>
    {!selectMode && !route.shared && (!route.home || route.query) && !disabled('nav') &&
      <button className="icon" aria-label="Home" title="Home" onClick={home}><Icon name="home" /></button>}
    {!selectMode && <span className={`page-title ${route.viewer ? 'viewer-caption' : ''}`}>{text}</span>}
    {selectMode ? <div className="selection-actions">
      <span role="status">{selected.size} selected</span>
      <button disabled={!selected.size} onClick={() => openPanel('tag')}>Edit tags</button>
      <button onClick={() => setSelected(new Set(page.items.map(item => item.id)))}>Select all loaded</button>
      {selected.size > 0 && <button onClick={() => setSelected(new Set())}>Clear selection</button>}
      <button onClick={() => openPanel(null)}>Done</button>
    </div> : <>
      {canSearch && !route.query && <button className={route.home ? "icon primary" : "icon"} aria-label="Search" title="Search"
        aria-expanded={panel === 'search'} onClick={searchHome}><Icon name="search" /></button>}
      {route.category && !disabled('search') && <button className="icon" aria-label="Search" title="Search"
        onClick={() => { go('/'); searchHome() }}><Icon name="search" /></button>}
      {route.name !== 'plugin-status' && canPlay(app) && <button className="icon" aria-label="Play slideshow" title="Play slideshow"
        onClick={() => go(playPath(route.query))}><Icon name="play" /></button>}
      {route.name === 'play' ? children : !route.category && !route.viewer && route.name !== 'plugin-status' && <Menu />}
      {(route.viewer || route.name === 'play') && <button className="icon help-button" aria-label="Shortcuts" title="Shortcuts"
        aria-expanded={panel === 'help'} onClick={() => openPanel('help', true)}>?</button>}
    </>}
    {route.name !== 'play' && route.name !== 'plugin-status' && !route.home && !route.viewer && !route.category && !selectMode && <StatusStrip />}
  </header>
}
