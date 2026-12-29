import { useEffect, type ReactNode } from 'react'
import { useAppContext } from '../AppContext'
import { canPlay, leaveViewer } from '../keys'
import { photosPath, playPath, viewerPath } from '../routes'
import { Menu } from './Menu'
import { Icon } from './Icon'
import { TabBar } from './TabBar'
import { countLabel, formatDay } from '../utils/format'
import { SelectionBar } from './SelectionBar'
import { SortControl } from './SortControl'
import { usePersonName } from './usePersonName'
import { toAbsoluteUrl } from '../utils/toAbsoluteUrl'

export function NavBar({children}: {children?: ReactNode}) {
  const app = useAppContext()
  const {config, route, panel, openPanel, chrome, selectMode, page, editable,
    index, back, go, loading} = app
  const group = route.name === 'photos' && !!route.query
  const top = route.name === 'photos' && !group || route.name === 'browse' || route.search
  const dark = route.viewer || route.name === 'play'
  const caption = index < 0 ? '' :
    (page.story?.search ? '' : `${formatDay(page.items[index].date)} · `) +
    `${(page.offset + index + 1).toLocaleString()} of ${page.total.toLocaleString()}`
  const count = route.name === 'photos' && !loading && page.total > 0 ? countLabel(page) : ''
  const text = route.viewer ? caption
    : route.search || route.name === 'browse' ? config.title
    : route.name === 'plugin-status' ? 'Plugins'
    : route.name === 'similar' ? 'Similar photos'
    : route.category ? 'More stories' : count ? `${page.title} · ${count}` : page.title
  const tab = route.name === 'browse' ? route.category[0].toUpperCase() + route.category.slice(1)
    : route.search && route.query ? page.title : text
  useEffect(() => {
    document.title = tab && tab !== config.title ? `${tab} · ${config.title}` : config.title ?? ''
  }, [tab, config.title])
  const naming = usePersonName()
  if (selectMode && (panel === 'tag' || panel === 'move' || panel === 'zip')) return null
  const classes = [
    'gallery-bar',
    route.viewer ? 'viewer-bar' : '',
    route.viewer && !chrome ? 'chrome-hidden' : '',
    route.search && route.query ? 'search-results-bar' : '',
    route.name === 'play' ? 'play-bar' : '',
  ].join(' ')
  return <><header className={classes}>
    {!selectMode && !top && <button className="icon" aria-label="Back"
      title="Back" onClick={() => route.viewer ? leaveViewer(app) : back()}><Icon name="back" /></button>}
    {!selectMode && dark && <button className="icon" aria-label="Photos" title="Photos"
      onClick={() => go('/photos')}><Icon name="photos" /></button>}
    {!selectMode && group && page.face &&
      <img className="avatar" alt="" src={toAbsoluteUrl(`files/faces/${page.face}`)} />}
    {!selectMode && <span className={`page-title ${route.viewer ? 'viewer-caption' : ''}`}>{route.name !== 'photos' ? text : <>
      {editable && page.nameable && page.total > 0 ? naming.button : <span className="title-text">{page.title}</span>}
      {count && <small><span className="count-separator"> · </span>{count}</small>}</>}</span>}
    {route.viewer && page.story?.search && <button className="story-search" title="Show the whole story"
      onClick={() => go(viewerPath(route.id, page.story!.query))}><span>{page.story.search}</span> ×</button>}
    {selectMode ? <SelectionBar /> : <>
      <SortControl />
      {route.name === 'similar' && <button onClick={() =>
        go(photosPath([route.category, route.query].filter(Boolean).join(' ')))}>Show as list</button>}
      {canPlay(app) && <button className="icon" aria-label="Play slideshow" title="Play slideshow"
        onClick={() => go(playPath(route.query))}><Icon name="play" /></button>}
      {route.name === 'play' ? children : !route.category && !route.viewer && route.name !== 'plugin-status' &&
        !(route.search && !route.query) && <Menu place="actions" />}
      {!dark && <TabBar place="bar" />}
      {dark && <button className="icon help-button" aria-label="Shortcuts" title="Shortcuts"
        aria-expanded={panel === 'help'} onClick={() => openPanel('help', true)}>?</button>}
    </>}
  </header>{group && naming.error}</>
}
