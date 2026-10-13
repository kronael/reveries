import { createContext, useContext, useEffect, useRef, useState, type ReactNode } from 'react'
import { useLocation, useNavigate } from 'react-router-dom'
import { entry, eventStream } from './api/api'
import type { Entry } from './api/models'
import { usePage } from './api/usePage'
import { useAppConfig } from './config/useAppConfig'
import { routeOf, searchPath, viewerPath } from './routes'
import { useSingleView } from './store/single-view-store'
import { useTagWrites } from './panels/useTagWrites'
import { panels } from './panels/registry'
import useBodyDimensions from './utils/useBodyDimensions'

type Panel = typeof panels[number]['id'] | null

function routePanel(name: string) {
  return name === 'tags' || name === 'years' ? 'search' : null
}

function useGallery() {
  const location = useLocation()
  const navigate = useNavigate()
  const route = routeOf(location.pathname, location.search)
  const config = useAppConfig()
  const phone = useBodyDimensions().width < 768
  const windowPage = usePage(route.query, route.id, route.shared)
  const [panel, setPanel] = useState<Panel>(routePanel(route.name))
  const [selected, setSelected] = useState(new Set<string>())
  const [selectMode, setSelectMode] = useState(false)
  const [menu, setMenu] = useState(false)
  const anchor = useRef('')
  const lastViewed = useRef('')
  const [fullEntry, setFullEntry] = useState<Entry | null>(null)
  const [entryError, setEntryError] = useState('')
  const [refresh, setRefresh] = useState(0)
  const [chrome, setChrome] = useState(true)
  const [searchText, setSearchText] = useState(route.text)
  useEffect(() => setSearchText(route.text), [route.text])
  const preferences = useSingleView()
  const tagWrites = useTagWrites()
  const pageDisabled = config.pages?.disabled || []
  const mediaDisabled = route.viewer ? config.pages?.mediaView?.disabled || [] : []
  const disabled = (feature: string) => pageDisabled.includes(feature) || mediaDisabled.includes(feature as never)
  const editable = !config.disabled?.includes('edit') && !disabled('edit') && !disabled('tag')
  const canSearch = !disabled('search') && !route.shared
  const availablePanels = panels.filter(item => !disabled(item.flag) &&
    (item.id !== 'search' || canSearch) && (item.id !== 'tag' || editable) &&
    (!item.viewerOnly || route.viewer))

  useEffect(() => {
    const owner = routePanel(route.name)
    if (owner && availablePanels.some(item => item.id === owner)) setPanel(owner)
    else if (!availablePanels.some(item => item.id === panel)) setPanel(null)
    if (selectMode) {
      setSelected(new Set())
      setSelectMode(false)
      anchor.current = ''
      setPanel(null)
    }
    setMenu(false)
    setChrome(true)
  }, [location.pathname, location.search])

  useEffect(() => {
    setFullEntry(null)
    setEntryError('')
    const id = route.id || route.seed
    if (!id) return
    const controller = new AbortController()
    entry(id, controller.signal).then(setFullEntry).catch(error => {
      if (error.name !== 'AbortError') setEntryError(error.message)
    })
    return () => controller.abort()
  }, [route.id, route.seed, refresh])

  const refreshWindow = useRef(() => {})
  refreshWindow.current = () => {
    void windowPage.reset(windowPage.firstVisible.current, route.viewer ? route.id : '')
    setRefresh(value => value + 1)
  }
  useEffect(() => {
    if (!config.disabled?.includes('serverEvents'))
      return eventStream(() => refreshWindow.current())
  }, [config])

  useEffect(() => {
    if (windowPage.loading) return
    const available = new Set(windowPage.page.items.map(item => item.id))
    setSelected(previous => {
      const next = new Set([...previous].filter(id => available.has(id)))
      return next.size === previous.size ? previous : next
    })
  }, [windowPage.page.items, windowPage.loading])

  function openPanel(next: Panel) {
    if (next && !availablePanels.some(item => item.id === next)) return
    const value = next === panel ? null : next
    setPanel(value)
    setMenu(false)
    if (value !== 'tag') {
      setSelected(new Set())
      setSelectMode(false)
      anchor.current = ''
    }
    setChrome(true)
  }

  function toggle(id: string, range = false) {
    if (!selectMode) startSelection()
    setSelected(previous => {
      const next = new Set(previous)
      const items = windowPage.page.items
      const start = items.findIndex(item => item.id === anchor.current)
      const end = items.findIndex(item => item.id === id)
      const ids = range && start >= 0 && end >= 0
        ? items.slice(Math.min(start, end), Math.max(start, end) + 1).map(item => item.id) : [id]
      const remove = previous.has(id)
      ids.forEach(value => remove ? next.delete(value) : next.add(value))
      return next
    })
    anchor.current = id
  }

  function submit(query: string) {
    if (route.shared) return
    openPanel(null)
    navigate(searchPath(query))
  }

  function startSelection() {
    if (!editable || route.viewer) return
    setPanel(null)
    setMenu(false)
    setSelectMode(true)
  }

  function openItem(id: string) {
    lastViewed.current = id
    navigate(viewerPath(id, route.query), {state: {returnTo: location.pathname + location.search}})
  }

  function back() {
    if (route.shared) return
    navigate(location.state?.returnTo || searchPath(route.query))
  }

  return {phone, availablePanels, ...windowPage, ...preferences, ...tagWrites, route, config, panel, openPanel,
    selected, setSelected,
    toggle, selectMode, startSelection, editable, disabled, canSearch, menu, setMenu,
    fullEntry: fullEntry?.id.startsWith(route.id || route.seed) ? fullEntry : null,
    entryError, refresh, chrome, setChrome, searchText, setSearchText,
    lastViewed, submit, openItem, back}
}

const GalleryContext = createContext<ReturnType<typeof useGallery> | null>(null)

export function AppContextProvider({children}: {children: ReactNode}) {
  const gallery = useGallery()
  return <GalleryContext.Provider value={gallery}>{children}</GalleryContext.Provider>
}

export function useAppContext() {
  const context = useContext(GalleryContext)
  if (!context) throw new Error('Gallery context is missing')
  return context
}
