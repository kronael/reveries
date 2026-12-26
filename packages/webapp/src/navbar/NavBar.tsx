import { useEffect, type ReactNode } from 'react'
import { useAppContext } from '../AppContext'
import { canPlay, leaveViewer } from '../keys'
import { photosPath, playPath, viewerPath } from '../routes'
import { Menu } from './Menu'
import { Icon } from './Icon'
import { countLabel, formatDay } from '../utils/format'
import { SelectionBar } from './SelectionBar'
import { SortControl } from './SortControl'
import { createUuid } from '../panels/useTagWrites'
import { toAbsoluteUrl } from '../utils/toAbsoluteUrl'

export function NavBar({children}: {children?: ReactNode}) {
  const app = useAppContext()
  const {config, route, panel, openPanel, chrome,
    canSearch, selectMode, page, editable, sendTag,
    index, home, back, searchHome, go, loading} = app
  const group = route.name === 'photos' && !!route.query
  const caption = index < 0 ? '' :
    (page.story?.search ? '' : `${formatDay(page.items[index].date)} · `) +
    `${(page.offset + index + 1).toLocaleString()} of ${page.total.toLocaleString()}`
  const count = route.name === 'photos' && !loading && page.total > 0 ? ` · ${countLabel(page)}` : ''
  const text = route.viewer ? caption
    : route.home ? config.title
    : route.name === 'plugin-status' ? 'Plugins'
    : route.name === 'similar' ? 'Similar'
    : route.category ? '' : page.title + count
  useEffect(() => {
    document.title = text && text !== config.title ? `${text} · ${config.title}` : config.title ?? ''
  }, [text, config.title])
  function namePerson() {
    const name = window.prompt('Name this person')?.trim()
    if (name) void sendTag({type: 'userAction', id: createUuid(), targetIds: page.items.map(item => item.id),
      actions: [{action: 'addTag', value: `person/${name}`}]})
  }
  const homeButton = <button className="icon in-tabs" aria-label="Home" title="Home" onClick={home}><Icon name="home" /></button>
  if (selectMode && (panel === 'tag' || panel === 'move' || panel === 'zip')) return null
  const classes = [
    'gallery-bar',
    route.category && !text ? 'in-tabs' : '',
    route.viewer ? 'viewer-bar' : '',
    route.viewer && !chrome ? 'chrome-hidden' : '',
    route.home && route.query ? 'search-results-bar' : '',
    route.name === 'play' ? 'play-bar' : '',
  ].join(' ')
  return <header className={classes}>
    {!selectMode && (group || route.viewer || route.name === 'play') && <button className="icon" aria-label="Back"
      title="Back" onClick={() => route.viewer ? leaveViewer(app) : back()}><Icon name="back" /></button>}
    {!selectMode && !group && (!route.home || route.query) && homeButton}
    {!selectMode && group && page.face &&
      <img className="avatar" alt="" src={toAbsoluteUrl(`files/faces/${page.face}`)} />}
    {!selectMode && <span className={`page-title ${route.viewer ? 'viewer-caption' : ''}`}>{!group ? text : <>
      {editable && page.nameable && page.total > 0
        ? <button className="name-person" onClick={namePerson}>Name this person</button> : page.title}
      {count && <small><span className="count-separator"> · </span>{countLabel(page)}</small>}</>}</span>}
    {route.viewer && page.story?.search && <button className="story-search" title="Show the whole story"
      onClick={() => go(viewerPath(route.id, page.story!.query))}><span>{page.story.search}</span> ×</button>}
    {selectMode ? <SelectionBar /> : <>
      <SortControl />
      {route.name === 'similar' && <button onClick={() =>
        go(photosPath([route.category, route.query].filter(Boolean).join(' ')))}>List</button>}
      {route.query && !page.story && page.total > 0 && ['', 'search', 'photos'].includes(route.name) &&
        !page.inTrash &&
        <button onClick={() => go(`/browse/stories?${new URLSearchParams({q: route.query})}`)}>Stories</button>}
      {canSearch && !route.query && <button className="icon in-tabs" aria-label="Search" title="Search"
        aria-expanded={panel === 'search'} onClick={searchHome}><Icon name="search" /></button>}
      {canPlay(app) && <button className="icon" aria-label="Play slideshow" title="Play slideshow"
        onClick={() => go(playPath(route.query))}><Icon name="play" /></button>}
      {group && homeButton}
      {route.name === 'play' ? children : !route.category && !route.viewer && route.name !== 'plugin-status' && <Menu place="bar" />}
      {(route.viewer || route.name === 'play') && <button className="icon help-button" aria-label="Shortcuts" title="Shortcuts"
        aria-expanded={panel === 'help'} onClick={() => openPanel('help', true)}>?</button>}
    </>}
  </header>
}
