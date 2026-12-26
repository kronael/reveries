import { navigate, type Location } from './history'
import { afterPath, groupHome, photosPath, viewerPath, type routeOf } from './routes'
import type { usePage } from './api/usePage'
import type { useSavedPosition } from './useSavedPosition'

export function useGalleryNavigation(
  location: Location,
  route: ReturnType<typeof routeOf>,
  windowPage: ReturnType<typeof usePage>,
  save: ReturnType<typeof useSavedPosition>['save'],
  lastViewed: ReturnType<typeof useSavedPosition>['lastViewed'],
) {
  const {page, loading, error, more, before, reset} = windowPage
  const index = route.viewer ? page.items.findIndex(item => item.id.startsWith(route.id)) : -1

  function go(path: string) {
    save(true)
    navigate(path, {state: {previous: location.key, returnTo: location.pathname + location.search}})
  }

  function home() {
    if (!route.home || route.query) go('/')
  }

  function openItem(id: string) {
    lastViewed.current = id
    go(viewerPath(id, route.query))
  }

  function back() {
    save(true)
    if (location.state?.previous) navigate(-1)
    else {
      const fallback = route.viewer || route.name === 'play' && route.query ? photosPath(route.query)
        : route.name === 'photos' && route.query ? groupHome(route.query) : '/'
      navigate(location.state?.returnTo || fallback, {replace: true})
    }
  }

  async function move(position: number) {
    if (!page.total || loading || error || index < 0) return
    if (page.story && page.offset + index === page.total - 1 && position >= page.total)
      return go(afterPath(route.query))
    const target = Math.max(0, Math.min(page.total - 1, position))
    const end = page.offset + page.items.length
    let next = page
    if (target === end) next = await more() || page
    else if (target === page.offset - 1) next = await before() || page
    else if (target > end || target < page.offset) {
      next = await reset(Math.floor(target / 200) * 200) || page
    }
    const result = next.items[target - next.offset]
    if (result) navigate(viewerPath(result.id, route.query), {replace: true, state: location.state})
  }

  return {go, home, openItem, back, index, move}
}
