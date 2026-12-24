import { lazy, Suspense, useEffect, useLayoutEffect } from 'react'
import { Redirect } from './history'
import { useAppContext } from './AppContext'
import { NavBar } from './navbar/NavBar'
import { TabBar } from './navbar/TabBar'
import { PanelSlot } from './panels/PanelSlot'
import { List } from './list/List'
import { MediaView } from './single/MediaView'
import { Browse } from './browse/Browse'
import Plugins from './Plugins'
import { Slideshow } from './slideshow/Slideshow'
import { photosPath } from './routes'
import { cancel } from './graphics/transition'
import { handleKey } from './keys'

const Map = lazy(() => import('./map/Map').then(({Map}) => ({default: Map}),
  () => ({default: () => <p role="alert">The map could not load. Reload the page.</p>})))

export function AppRoutes() {
  const app = useAppContext()
  const {route, disabled, selectMode, panel, reduceMotion, locationKey} = app
  useLayoutEffect(() => cancel, [locationKey])
  useEffect(() => {
    const keydown = (event: KeyboardEvent) => handleKey(event, app)
    window.addEventListener('keydown', keydown)
    return () => window.removeEventListener('keydown', keydown)
  })
  if (!route.valid || route.name === 'years' && disabled('date') ||
    route.name === 'tags' && disabled('tag') || route.name === 'map' && disabled('map') ||
    route.name === 'similar' && disabled('similar') ||
    route.category === 'years' && disabled('date') ||
    route.category === 'people' && (disabled('people') || disabled('tag')) ||
    route.category === 'trips' && (disabled('journey') || disabled('tag')) ||
    route.category === 'users' && !window.__homeGallery?.user ||
    route.category === 'places' && disabled('map'))
    return <Redirect to="/" />
  if (route.name === 'years') return <Redirect to={route.query ? photosPath(route.query) : '/browse/years'} />
  if (route.name === 'tags') return <Redirect to="/browse/albums" />
  const dark = route.viewer || route.name === 'play'
  const tabbed = !dark && !selectMode && !disabled('nav')
  const classes = ['gallery', dark ? 'is-viewer' : '',
    selectMode ? 'select-mode' : '', tabbed ? 'tabbed' : ''].join(' ')
  return <div data-reduce-motion={reduceMotion || undefined} className={classes}>
    {route.name === 'play' ? <><Slideshow /><PanelSlot /></> : <>
      <NavBar />
      <div className="gallery-content">
        {route.viewer ? <MediaView /> : route.name === 'map' ? <Suspense><Map /></Suspense> :
          route.name === 'plugin-status' ? <Plugins /> :
          route.home || route.category ? <Browse /> : <List key={route.query} />}
        {panel !== 'search' && <PanelSlot />}
      </div>
      {tabbed && <TabBar />}
    </>}
  </div>
}
