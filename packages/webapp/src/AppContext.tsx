import { createContext, useContext, useEffect, useLayoutEffect, useRef, useState, type ReactNode } from 'react'
import { navigate, useLocation } from './history'
import { entry, eventStream } from './api/api'
import type { Entry } from './api/models'
import { usePage } from './api/usePage'
import { useAppConfig } from './config/useAppConfig'
import { routeOf, photosPath, searchPath, viewerPath } from './routes'
import { useSingleView } from './store/single-view-store'
import { useTagWrites } from './panels/useTagWrites'
import { panels } from './panels/registry'
import useBodyDimensions from './utils/useBodyDimensions'

type Panel = typeof panels[number]['id'] | null

interface Position {
  draft: string
  submitted: string
  focus: string
  focusRail: string
  offset: number
  photo: string
  photoDelta: number
  scroll: Record<string, number>
  section: string
  sectionDelta: number
  sectionOffset: number
  rails: Record<string, {key: string, offset: number, delta: number}>
  paused?: boolean
}


function useGallery() {
  const location = useLocation()
  const route = routeOf(location.pathname, location.search)
  const config = useAppConfig()
  const phone = useBodyDimensions().width < 768
  const windowPage = usePage(route.query, route.id, route.name === 'play')
  const [panel, setPanel] = useState<Panel>(null)
  const [selected, setSelected] = useState(new Set<string>())
  const [selectMode, setSelectMode] = useState(false)
  const [moved, setMoved] = useState('')
  const [openStacks, setOpenStacks] = useState<ReadonlySet<string>>(new Set())
  const [menu, setMenu] = useState<'' | 'bar' | 'tab'>('')
  const anchor = useRef('')
  const lastViewed = useRef('')
  const [fullEntry, setFullEntry] = useState<Entry | null>(null)
  const [entryError, setEntryError] = useState('')
  const [refresh, setRefresh] = useState(0)
  const [chrome, setChrome] = useState(true)
  const [searchText, setSearchText] = useState(route.text)
  const searchDraft = useRef(route.text)
  const submittedSearch = useRef(route.name === 'search' ? route.query : '')
  const positions = useRef(new Map<string, Position>())
  const position = positions.current.get(location.key)
  const restored = useRef('')
  const restorePending = useRef(false)
  const [restoreRevision, setRestoreRevision] = useState(0)
  const restoring = useRef(false)
  const focused = useRef('')
  function save(force = false) {
    if (restoring.current && !force) return
    const scroll: Record<string, number> = {}
    const railsNear = Array.from(document.querySelectorAll<HTMLElement>('.group-rail'))
      .sort((a, b) => {
        const bounds = a.closest('.year-sections')!.getBoundingClientRect()
        const distance = (node: HTMLElement) => {
          const box = node.getBoundingClientRect()
          return Math.max(bounds.top - box.bottom, box.top - bounds.bottom, 0)
        }
        return distance(a) - distance(b)
      }).slice(0, 8)
    const nodes = Array.from(document.querySelectorAll<HTMLElement>('[data-position]'))
      .filter(node => !node.classList.contains('group-rail')).concat(railsNear)
    for (const node of nodes) scroll[node.dataset.position!] =
      node.classList.contains('group-rail') || node.classList.contains('categories') ? node.scrollLeft : node.scrollTop
    const active = document.activeElement as HTMLElement | null
    const rails: Position['rails'] = {}
    railsNear.forEach(node => {
      const left = node.getBoundingClientRect().left
      const card = [active?.closest<HTMLElement>('[data-group]'),
        ...node.querySelectorAll<HTMLElement>('[data-group]')].find(card => card?.closest('.group-rail') === node &&
          card.getBoundingClientRect().right > left && card.getBoundingClientRect().left < node.getBoundingClientRect().right)
      if (card) rails[node.dataset.position!] = {key: card.dataset.group!,
        offset: Number(card.dataset.offset), delta: card.getBoundingClientRect().left - left}
    })
    const sections = document.querySelector<HTMLElement>('.year-sections')
    const firstSection = active?.closest<HTMLElement>('[data-section]') || sections && Array.from(sections.querySelectorAll<HTMLElement>('[data-section]'))
      .find(node => node.getBoundingClientRect().bottom > sections.getBoundingClientRect().top)
    const focus = active?.closest<HTMLElement>('[data-focus]')?.dataset.focus ||
      active?.closest<HTMLElement>('[data-group]')?.dataset.group ||
      active?.closest<HTMLElement>('[data-photo]')?.dataset.photo || active?.getAttribute('aria-label') || ''
    const photo = route.viewer ? route.id : windowPage.page.items[
      windowPage.firstVisible.current - windowPage.page.offset]?.id || ''
    const tile = Array.from(document.querySelectorAll<HTMLElement>('[data-photo]'))
      .find(node => node.dataset.photo === photo)
    const stream = document.querySelector('.stream-scroll')
    const photoDelta = tile && stream ? stream.getBoundingClientRect().top - tile.getBoundingClientRect().top : 0
    positions.current.set(location.key, {focus, focusRail: active?.closest<HTMLElement>('.group-rail')?.dataset.position || '', photoDelta, section: firstSection?.dataset.section || '',
      sectionDelta: firstSection && sections ? firstSection.getBoundingClientRect().top - sections.getBoundingClientRect().top : 0,
      sectionOffset: Number(sections?.dataset.offset || 0) + (firstSection && sections
        ? Array.from(sections.querySelectorAll('[data-section]')).indexOf(firstSection) : 0), rails, offset: windowPage.firstVisible.current,
      photo, scroll, draft: searchDraft.current, submitted: submittedSearch.current})
    while (positions.current.size > 32)
      positions.current.delete(positions.current.keys().next().value!)
  }
  function go(path: string) {
    save(true)
    navigate(path, {state: {previous: location.key,
      returnTo: location.pathname + location.search}})
  }
  useLayoutEffect(() => {
    if (restored.current !== location.key) {
      restored.current = location.key
      focused.current = ''
      restorePending.current = false
      restoring.current = !!position?.focus
      if (position) {
        searchDraft.current = position.draft
        submittedSearch.current = position.submitted
        setSearchText(position.draft)
        lastViewed.current = position.photo
        if (!route.viewer && !route.category) restorePending.current = true
      }
    }
    document.querySelectorAll<HTMLElement>('[data-position]').forEach(node => {
      const value = !route.category && node.dataset.position !== 'photos'
        ? position?.scroll[node.dataset.position!] : undefined
      if (value != null) {
        if (node.classList.contains('group-rail') || node.classList.contains('categories')) node.scrollLeft = value
        else node.scrollTop = value
      }
    })
  }, [location.key, windowPage.revision])
  useEffect(() => {
    if (!restorePending.current || !position) return
    void windowPage.reset(position.offset, position.photo).then(() => {
      if (restored.current !== location.key) return
      restorePending.current = false
      setRestoreRevision(value => value + 1)
    })
  }, [location.key])
  function restoreFocus() {
    if (route.category || restorePending.current || windowPage.loading || focused.current === location.key || !position?.focus) return
    let target = Array.from(document.querySelectorAll<HTMLElement>('[data-focus], [data-photo], [aria-label]'))
      .find(node => node.dataset.focus === position.focus || node.dataset.photo === position.focus || node.dataset.stack?.split(' ').includes(position.focus) || node.getAttribute('aria-label') === position.focus)
    if (!target && windowPage.page.items.some(item => item.id === position.focus)) return
    target ||= document.querySelector<HTMLElement>('[data-photo]') || undefined
    if (target) {
      (target.querySelector<HTMLElement>('button') || target).focus({preventScroll: true})
      focused.current = location.key
      restoring.current = false
    }
  }
  useEffect(restoreFocus, [location.key, windowPage.revision, windowPage.loading, restoreRevision])
  const recordPosition = useRef(save)
  recordPosition.current = save
  useEffect(() => {
    const record = () => recordPosition.current()
    document.addEventListener('scroll', record, true)
    return () => document.removeEventListener('scroll', record, true)
  }, [location.key])
  useEffect(() => {
    if (!position && route.name === 'search' && route.query !== submittedSearch.current) {
      submittedSearch.current = route.query
      searchDraft.current = route.query
      setSearchText(route.query)
    }
  }, [location.key])
  function setDraft(value: string) {
    searchDraft.current = value
    setSearchText(value)
  }
  function home() { if (!route.home || route.query) go('/') }
  function searchHome() {
    setSearchText(searchDraft.current)
    setPanel('search')
    const path = searchPath(submittedSearch.current)
    if (!route.home) go(path)
    else if (submittedSearch.current && route.query !== submittedSearch.current) {
      save()
      navigate(path, {replace: true, state: location.state})
    }
  }
  useEffect(() => {
    const clear = () => {
      positions.current.clear()
      restoring.current = false
      restorePending.current = false
      focused.current = ''
      searchDraft.current = ''
      submittedSearch.current = ''
      setSearchText('')
    }
    window.addEventListener('gallery-auth-error', clear)
    return () => window.removeEventListener('gallery-auth-error', clear)
  }, [])
  const preferences = useSingleView()
  const tagWrites = useTagWrites()
  const pageDisabled = config.pages?.disabled || []
  const mediaDisabled = route.viewer ? config.pages?.mediaView?.disabled || [] : []
  const disabled = (feature: string) => pageDisabled.includes(feature) || mediaDisabled.includes(feature as never)
  const editable = !config.disabled?.includes('edit') && !disabled('edit') && !disabled('tag')
  const canSearch = !disabled('search') && route.home
  const availablePanels = panels.filter(item => (!item.flag || !disabled(item.flag)) &&
    (item.id !== 'search' || canSearch) && (item.id !== 'tag' || editable) && (item.id !== 'move' || selectMode && window.__homeGallery?.user?.move) &&
    (item.id !== 'share' || route.viewer && !window.__homeGallery?.shareSession))
  const index = route.viewer ? windowPage.page.items.findIndex(item => item.id.startsWith(route.id)) : -1

  async function move(position: number) {
    const {page, loading, error, more, before, reset} = windowPage
    if (disabled('nav') || !page.total || loading || error || index < 0) return
    const target = Math.max(0, Math.min(page.total - 1, position))
    let next = page
    if (target >= page.offset + page.items.length)
      next = (target === page.offset + page.items.length
        ? await more() : await reset(Math.floor(target / 200) * 200)) || page
    else if (target < page.offset)
      next = (target === page.offset - 1 ? await before() : await reset(Math.floor(target / 200) * 200)) || page
    const result = next.items[target - next.offset]
    if (result) navigate(viewerPath(result.id, route.query), {replace: true, state: location.state})
  }

  useEffect(() => {
    if (!availablePanels.some(item => item.id === panel) || (panel === 'tag' && !route.viewer)) setPanel(null)
    if (selectMode) {
      setSelected(new Set())
      setSelectMode(false)
      anchor.current = ''
      setPanel(null)
    }
    setMenu('')
    setChrome(true)
  }, [location.pathname, location.search])

  useEffect(() => {
    const id = route.id || route.seed
    setFullEntry(current => current && id && current.id.startsWith(id) ? current : null)
    setEntryError('')
    if (!id) return
    const controller = new AbortController()
    entry(id, controller.signal).then(setFullEntry).catch(error => {
      if (error.name === 'AbortError') return
      if ([401, 403, 404].includes(error.status)) setFullEntry(null)
      setEntryError(error.message)
    })
    return () => controller.abort()
  }, [route.id, route.seed, refresh])

  const refreshWindow = useRef(() => {})
  refreshWindow.current = () => {
    if (route.category) save(true)
    const visiblePhoto = windowPage.page.items[windowPage.firstVisible.current - windowPage.page.offset]?.id || ''
    void windowPage.reset(windowPage.firstVisible.current, route.viewer ? route.id : visiblePhoto)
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

  function openPanel(next: Panel, keepSelection = false) {
    if (next && !availablePanels.some(item => item.id === next)) return
    const value = next === panel ? null : next
    setPanel(value)
    setMenu('')
    if (value !== 'tag' && !keepSelection) {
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
    openPanel(null)
    if (route.name === 'search') searchDraft.current = route.query
    go(query ? searchPath(query) : photosPath(''))
    submittedSearch.current = query
    searchDraft.current = query
    setSearchText(query)
  }

  function startSelection() {
    if (!editable || route.viewer) return
    setPanel(null)
    setMenu('')
    setSelectMode(true)
    setMoved('')
  }

  function finishMove(message: string) {
    setMoved(message)
    setSelected(new Set())
    openPanel(null, true)
  }

  function openItem(id: string) {
    lastViewed.current = id
    go(viewerPath(id, route.query))
  }

  function back() {
    save(true)
    if (location.state?.previous) navigate(-1)
    else navigate(location.state?.returnTo || (route.viewer ? photosPath(route.query) : '/'), {replace: true})
  }

  return {restoreFocus, restoringPhoto: !!position && !route.viewer && !route.category &&
    (restored.current !== location.key || restorePending.current), phone, locationKey: location.key, finishRestore: () => { restoring.current = false }, availablePanels, index, move, ...windowPage, ...preferences, ...tagWrites, route, config, panel, openPanel,
    selected, setSelected,
    moved, finishMove, toggle, selectMode, startSelection, editable, disabled, canSearch, menu, setMenu,
    fullEntry: fullEntry?.id.startsWith(route.id || route.seed) ? fullEntry : null,
    entryError, retryEntry: () => setRefresh(value => value + 1), refresh, chrome, setChrome, searchText, setSearchText: setDraft, home, searchHome, go, positions, position,
    lastViewed, openStacks, setOpenStacks, submit, openItem, back, refreshAll: () => refreshWindow.current()}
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
