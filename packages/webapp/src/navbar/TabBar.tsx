import { useAppContext } from '../AppContext'
import { photosPath } from '../routes'
import { Icon } from './Icon'
import { Menu } from './Menu'

export function TabBar() {
  const {route, panel, openPanel, home, searchHome, go} = useAppContext()
  const searching = panel === 'search' || route.name === 'search'
  const group = route.name === 'photos' && !!route.query // a group is under Home
  return <nav className="tab-bar" aria-label="Main">
    <button aria-current={!searching && (!route.name || route.name === 'browse' || group) ? 'page' : undefined}
      onClick={() => { openPanel(null); home() }}><Icon name="home" />Home</button>
    <button aria-current={!searching && route.name === 'photos' && !group ? 'page' : undefined} onClick={() => {
      openPanel(null)
      if (route.name !== 'photos' || route.query) go(photosPath(''))
    }}><Icon name="photos" />Photos</button>
    <button aria-current={searching ? 'page' : undefined}
      onClick={searchHome}><Icon name="search" />Search</button>
    <Menu place="tab" />
  </nav>
}
