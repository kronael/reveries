import { useEffect, useLayoutEffect, useRef, useState } from 'react'
import type { Location } from './history'
import type { routeOf } from './routes'
import type { usePage } from './api/usePage'
import type { SearchDraft } from './useSearchDraft'

interface RailPosition {
  key: string
  offset: number
  delta: number
}

export interface Position extends SearchDraft {
  focus: string
  focusRail: string
  offset: number
  photo: string
  photoDelta: number
  scroll: Record<string, number>
  section: string
  sectionDelta: number
  sectionOffset: number
  rails: Record<string, RailPosition>
  paused?: boolean
}

function isHorizontal(node: HTMLElement) {
  return node.classList.contains('group-rail') || node.classList.contains('categories')
}

function readRails(active: HTMLElement | null, scroll: Position['scroll']) {
  const rails: Position['rails'] = {}
  const nearby = Array.from(document.querySelectorAll<HTMLElement>('.group-rail'))
    .sort((a, b) => {
      const bounds = a.closest('.year-sections')!.getBoundingClientRect()
      function distance(node: HTMLElement) {
        const box = node.getBoundingClientRect()
        return Math.max(bounds.top - box.bottom, box.top - bounds.bottom, 0)
      }
      return distance(a) - distance(b)
    }).slice(0, 8)

  for (const rail of nearby) {
    const key = rail.dataset.position!
    scroll[key] = rail.scrollLeft
    const left = rail.getBoundingClientRect().left
    const activeCard = active?.closest<HTMLElement>('[data-group]')
    const cards = rail.querySelectorAll<HTMLElement>('[data-group]')
    const card = [activeCard, ...cards].find(card => {
      return card?.closest('.group-rail') === rail &&
        card.getBoundingClientRect().right > left &&
        card.getBoundingClientRect().left < rail.getBoundingClientRect().right
    })
    if (card) {
      rails[key] = {
        key: card.dataset.group!,
        offset: Number(card.dataset.offset),
        delta: card.getBoundingClientRect().left - left,
      }
    }
  }
  return rails
}

function readSection(active: HTMLElement | null) {
  const sections = document.querySelector<HTMLElement>('.year-sections')
  const rows = Array.from(sections?.querySelectorAll<HTMLElement>('[data-section]') ?? [])
  const section = active?.closest<HTMLElement>('[data-section]') ||
    rows.find(row => row.getBoundingClientRect().bottom > sections!.getBoundingClientRect().top)
  return {
    section: section?.dataset.section || '',
    sectionDelta: section && sections
      ? section.getBoundingClientRect().top - sections.getBoundingClientRect().top : 0,
    sectionOffset: Number(sections?.dataset.offset || 0) +
      (section && sections ? rows.indexOf(section) : 0),
  }
}

function readPosition(photo: string, offset: number, draft: SearchDraft): Position {
  const scroll: Position['scroll'] = {}
  const nodes = document.querySelectorAll<HTMLElement>('[data-position]')
  for (const node of nodes) {
    if (!node.classList.contains('group-rail')) {
      scroll[node.dataset.position!] = isHorizontal(node) ? node.scrollLeft : node.scrollTop
    }
  }
  const active = document.activeElement as HTMLElement | null
  const rails = readRails(active, scroll)
  const focus = active?.closest<HTMLElement>('[data-focus]')?.dataset.focus ||
    active?.closest<HTMLElement>('[data-group]')?.dataset.group ||
    active?.closest<HTMLElement>('[data-photo]')?.dataset.photo ||
    active?.getAttribute('aria-label') || ''
  const tile = Array.from(document.querySelectorAll<HTMLElement>('[data-photo]'))
    .find(node => node.dataset.photo === photo)
  const stream = document.querySelector('.stream-scroll')
  const photoDelta = tile && stream
    ? stream.getBoundingClientRect().top - tile.getBoundingClientRect().top : 0
  return {
    ...draft, ...readSection(active), photo, photoDelta, offset, scroll, rails, focus,
    focusRail: active?.closest<HTMLElement>('.group-rail')?.dataset.position || '',
  }
}

export function useSavedPosition(
  location: Location,
  route: ReturnType<typeof routeOf>,
  windowPage: ReturnType<typeof usePage>,
  readDraft: () => SearchDraft,
  restoreDraft: (draft: SearchDraft) => void,
) {
  // A reload, or a phone that dropped the tab, finds the positions of this tab again.
  const [kept] = useState(() => new Map<string, Position>(JSON.parse(sessionStorage.getItem('positions') || '[]')))
  const positions = useRef(kept)
  const position = positions.current.get(location.key)
  const lastViewed = useRef('')
  const restored = useRef('')
  const restorePending = useRef(false)
  const [restoreRevision, setRestoreRevision] = useState(0)
  const restoring = useRef(false)
  const focused = useRef('')

  function save(force = false) {
    if (restoring.current && !force) return
    const offset = windowPage.firstVisible.current
    const photo = route.viewer ? route.id :
      windowPage.page.items[offset - windowPage.page.offset]?.id || ''
    positions.current.set(location.key, readPosition(photo, offset, readDraft()))
    while (positions.current.size > 32)
      positions.current.delete(positions.current.keys().next().value!)
  }

  useLayoutEffect(() => {
    if (restored.current !== location.key) {
      restored.current = location.key
      focused.current = ''
      restorePending.current = false
      restoring.current = !!position?.focus
      if (position) {
        restoreDraft(position)
        lastViewed.current = position.photo
        if (!route.viewer && !route.category) restorePending.current = true
      }
    }
    if (route.category || !position) return
    for (const node of document.querySelectorAll<HTMLElement>('[data-position]')) {
      const key = node.dataset.position!
      const value = position.scroll[key]
      if (key === 'photos' || value == null) continue
      if (isHorizontal(node)) node.scrollLeft = value
      else node.scrollTop = value
    }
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
    if (route.category || restorePending.current || windowPage.loading) return
    if (focused.current === location.key || !position?.focus) return
    const focus = position.focus
    const nodes = document.querySelectorAll<HTMLElement>('[data-focus], [data-photo], [aria-label]')
    let target = Array.from(nodes).find(node =>
      node.dataset.focus === focus || node.dataset.photo === focus ||
      node.dataset.stack?.split(' ').includes(focus) || node.getAttribute('aria-label') === focus)
    if (!target && windowPage.page.items.some(item => item.id === focus)) return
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
    const keep = () => {
      recordPosition.current()
      sessionStorage.setItem('positions', JSON.stringify([...positions.current]))
    }
    window.addEventListener('pagehide', keep)
    return () => window.removeEventListener('pagehide', keep)
  }, [])

  useEffect(() => {
    const clear = () => {
      positions.current.clear()
      restoring.current = false
      restorePending.current = false
      focused.current = ''
      restoreDraft({draft: '', submitted: ''})
    }
    window.addEventListener('gallery-auth-error', clear)
    return () => window.removeEventListener('gallery-auth-error', clear)
  }, [])

  return {
    save, positions, position, lastViewed, restoreFocus,
    restoringPhoto: !!position && !route.viewer && !route.category &&
      (restored.current !== location.key || restorePending.current),
    finishRestore: () => { restoring.current = false },
  }
}
