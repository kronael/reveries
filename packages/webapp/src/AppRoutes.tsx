import { Navigate } from 'react-router-dom'
import { useAppContext } from './AppContext'
import { NavBar } from './navbar/NavBar'
import { PanelSlot } from './panels/PanelSlot'
import { List } from './list/List'
import { MediaView } from './single/MediaView'
import { Map } from './map/Map'

export function AppRoutes() {
  const {route, disabled, selectMode} = useAppContext()
  if (!route.valid || route.name === 'years' && disabled('date') ||
    route.name === 'tags' && disabled('tag') || route.name === 'map' && disabled('map'))
    return <Navigate to="/" replace />
  return <div className={`gallery ${route.viewer ? 'is-viewer' : ''} ${selectMode ? 'select-mode' : ''}`}>
    <NavBar />
    <div className="gallery-content">
      {route.viewer ? <MediaView /> : route.name === 'map' ? <Map /> : <List key={route.query} />}
      <PanelSlot />
    </div>
  </div>
}
