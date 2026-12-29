import { useAppContext } from '../AppContext'
import { Icon } from './Icon'
import { Menu } from './Menu'

export function TabBar({place}: {place: 'tab' | 'bar'}) {
  const {route, panel, openPanel, searchHome, go} = useAppContext()
  const searching = panel === 'search' || route.search
  const group = route.name === 'photos' && !!route.query
  const tab = place === 'tab'
  return <nav className={tab ? 'tab-bar' : 'top-tabs in-tabs'} aria-label="Main">
    <button title="Photos" aria-current={!searching && route.name === 'photos' && !group ? 'page' : undefined}
      onClick={() => { openPanel(null); if (route.name !== 'photos' || group) go('/photos') }}>
      <Icon name="photos" /><span>Photos</span></button>
    <button title="Browse" aria-current={!searching && (route.name === 'browse' || group) ? 'page' : undefined}
      onClick={() => { openPanel(null); if (route.name !== 'browse' || route.category !== 'years') go('/browse/years') }}>
      <Icon name="browse" /><span>Browse</span></button>
    <button title="Search" aria-current={searching ? 'page' : undefined}
      onClick={searchHome}><Icon name="search" /><span>Search</span></button>
    <Menu place={tab ? 'tab' : 'settings'} />
  </nav>
}
