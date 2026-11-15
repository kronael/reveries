import { useLayoutEffect } from 'react'
import { Navigate } from 'react-router-dom'
import { useAppContext } from './AppContext'
import { NavBar } from './navbar/NavBar'
import { PanelSlot } from './panels/PanelSlot'
import { List } from './list/List'
import { MediaView } from './single/MediaView'
import { Map } from './map/Map'
import { Browse } from './browse/Browse'
import { Slideshow } from './slideshow/Slideshow'
import { photosPath } from './routes'
import { cancel } from './graphics/transition'

export function AppRoutes() {
  const {route, disabled, selectMode, panel, reduceMotion, locationKey} = useAppContext()
  useLayoutEffect(() => cancel(), [locationKey])
  if (!route.valid || route.name === 'years' && disabled('date') ||
    route.name === 'tags' && disabled('tag') || route.name === 'map' && disabled('map') ||
    route.category === 'years' && disabled('date') ||
    route.category === 'people' && (disabled('people') || disabled('tag')) ||
    route.category === 'trips' && (disabled('journey') || disabled('tag')) ||
    route.category === 'users' && !window.__homeGallery?.user ||
    route.category === 'places' && disabled('map'))
    return <Navigate to="/" replace />
  if (route.name === 'years') return <Navigate to={route.query ? photosPath(route.query) : '/browse/years'} replace />
  if (route.name === 'tags') return <Navigate to="/browse/albums" replace />
  const dark = route.viewer || route.name === 'play'
  return <div data-reduce-motion={reduceMotion || undefined} className={`gallery ${dark ? 'is-viewer' : ''} ${selectMode ? 'select-mode' : ''}`}>
    {route.name === 'play' ? <Slideshow /> : <>
      <NavBar />
      <div className="gallery-content">
        {route.viewer ? <MediaView /> : route.name === 'map' ? <Map /> : route.home || route.category ? <Browse /> : <List key={route.query} />}
        {panel !== 'search' && <PanelSlot />}
      </div>
    </>}
  </div>
}
