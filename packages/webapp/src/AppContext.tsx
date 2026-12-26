import { createContext, useContext, useState, type ReactNode } from 'react'
import { useLocation } from './history'
import { routeOf } from './routes'
import { usePage } from './api/usePage'
import { useFullEntry } from './api/useFullEntry'
import { useGalleryRefresh } from './api/useGalleryRefresh'
import { useAppConfig } from './config/useAppConfig'
import { usePanels } from './panels/usePanels'
import { useTagWrites } from './panels/useTagWrites'
import { useSingleView } from './store/single-view-store'
import useBodyDimensions from './utils/useBodyDimensions'
import { useGalleryNavigation } from './useGalleryNavigation'
import { useSavedPosition } from './useSavedPosition'
import { useSearchDraft, type SearchDraft } from './useSearchDraft'
import { useSelection } from './useSelection'

const storyFlags = ['date', 'journey', 'tag']
// The features whose disabling takes a browse category away.
const categoryFlags: Record<string, string[]> = {
  years: ['date'], people: ['people', 'tag'], stories: storyFlags, after: storyFlags,
  trips: ['journey', 'tag'], places: ['map'],
}

function useGallery() {
  const location = useLocation()
  const route = routeOf(location.pathname, location.search)
  const config = useAppConfig()
  const phone = useBodyDimensions().width < 768
  const [openStacks, setOpenStacks] = useState<ReadonlySet<string>>(new Set())
  const pageDisabled = config.pages?.disabled || []
  const mediaDisabled = route.viewer ? config.pages?.mediaView?.disabled || [] : []
  const disabled = (feature: string) =>
    pageDisabled.includes(feature) || mediaDisabled.includes(feature as never)
  const canBrowse = (category: string) => !categoryFlags[category]?.some(disabled)
  const editable = !config.disabled?.includes('edit') && !disabled('edit') && !disabled('tag')
  const canSearch = !disabled('search') && route.home

  // The page starts loading before saved position restoration resets its window.
  const windowPage = usePage(route.query, route.id, route.name === 'play')
  const {save, ...position} = useSavedPosition(location, route, windowPage,
    (): SearchDraft => search.saved.current,
    (draft): void => search.restoreDraft(draft))
  const navigation = useGalleryNavigation(
    location, route, windowPage, save, position.lastViewed, disabled('nav'),
  )
  const search = useSearchDraft(location, route, position.position, navigation.go, save,
    (): void => panels.setPanel('search'),
    (): void => panels.openPanel(null))
  const preferences = useSingleView()
  const tagWrites = useTagWrites()
  const {clearSelection, ...selection} = useSelection(
    windowPage.page.items, windowPage.loading, editable && !route.viewer,
    (): void => panels.closeSelectionPanels(),
    (): void => panels.openPanel(null, true),
  )
  const panels = usePanels(location, route.viewer, canSearch, editable, selection.selectMode, clearSelection)
  const fullEntry = useFullEntry(route.id, route.seed)
  const refreshAll = useGalleryRefresh(config, route, windowPage, save, fullEntry.retryEntry)

  return {
    ...position, ...navigation, ...windowPage, ...preferences, ...tagWrites, ...selection, ...fullEntry,
    phone, locationKey: location.key, route, config, editable, disabled, canBrowse, canSearch,
    panel: panels.panel, openPanel: panels.openPanel, availablePanels: panels.availablePanels,
    menu: panels.menu, setMenu: panels.setMenu, chrome: panels.chrome, setChrome: panels.setChrome,
    searchText: search.searchText, setSearchText: search.setSearchText, searchHome: search.searchHome,
    submit: search.submit, openStacks, setOpenStacks, refreshAll,
  }
}

export type App = ReturnType<typeof useGallery>

const GalleryContext = createContext<App | null>(null)

export function AppContextProvider({children}: {children: ReactNode}) {
  const gallery = useGallery()
  return <GalleryContext.Provider value={gallery}>{children}</GalleryContext.Provider>
}

export function useAppContext() {
  const context = useContext(GalleryContext)
  if (!context) throw new Error('Gallery context is missing')
  return context
}
