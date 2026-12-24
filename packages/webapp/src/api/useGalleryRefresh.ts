import { useEffect, useRef } from 'react'
import { eventStream } from './api'
import type { AppConfig } from '../config/AppConfig'
import type { routeOf } from '../routes'
import type { usePage } from './usePage'

export function useGalleryRefresh(
  config: AppConfig,
  route: ReturnType<typeof routeOf>,
  windowPage: ReturnType<typeof usePage>,
  save: (force?: boolean) => void,
  retryEntry: () => void,
) {
  const refreshWindow = useRef(() => {})
  refreshWindow.current = () => {
    if (route.category) save(true)
    const {page, firstVisible, reset} = windowPage
    const visiblePhoto = page.items[firstVisible.current - page.offset]?.id || ''
    void reset(firstVisible.current, route.viewer ? route.id : visiblePhoto)
    retryEntry()
  }
  useEffect(() => {
    if (!config.disabled?.includes('serverEvents'))
      return eventStream(() => refreshWindow.current())
  }, [config])
  return () => refreshWindow.current()
}
