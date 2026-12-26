import { useEffect, useLayoutEffect, useRef, useState } from 'react'
import { useAppContext } from '../AppContext'
import type { BrowseRow } from '../api/models'
import { Rail } from './Rail'
import { SiteFooter } from './SiteFooter'
import { useBrowse } from './useBrowse'
import { photoNotFound } from '../api/useFullEntry'

export function useBrowseSections(category: string) {
  const {position, refresh, route} = useAppContext()
  const [offset, setOffset] = useState(position?.sectionOffset || 0)
  const sectionRestored = useRef(false)
  const lastRefresh = useRef(refresh)
  if (lastRefresh.current !== refresh) {
    sectionRestored.current = false
    lastRefresh.current = refresh
  }
  const around = !sectionRestored.current ? position?.section || '' : ''
  const {data, error, retry} = useBrowse(category, '', offset, !!category, around)
  const ref = useRef<HTMLDivElement>(null)
  const [active, setActive] = useState<string[]>([])

  const paged = useRef(false)

  useLayoutEffect(() => {
    ref.current?.scrollTo(0, 0)
    if (paged.current) ref.current?.querySelector<HTMLElement>('[data-section]')?.focus({preventScroll: true})
    paged.current = false
  }, [data?.offset])
  function turn(offset: number) {
    paged.current = true
    setOffset(offset)
  }
  useLayoutEffect(() => {
    const node = ref.current
    if (!node || !data) return

    const restore = () => {
      if (!position?.section) return
      const rows = Array.from(node.querySelectorAll<HTMLElement>('[data-section]'))
      const index = Math.max(0, Math.min(rows.length - 1, (position.sectionOffset || 0) - data.offset))
      const section = rows.find(row => row.dataset.section === position.section) ||
        !sectionRestored.current && rows[index]
      if (section) {
        node.scrollTop += section.getBoundingClientRect().top -
          node.getBoundingClientRect().top - (position.sectionDelta || 0)
      }
    }

    restore()
    if (!sectionRestored.current && position?.section && data.offset !== offset) {
      setOffset(data.offset)
    }
    sectionRestored.current = true
    const observer = new ResizeObserver(restore)
    observer.observe(node)
    return () => observer.disconnect()
  }, [data])

  useEffect(() => {
    setOffset(position?.sectionOffset || 0)
    setActive([])
    sectionRestored.current = false
  }, [category, route.query])

  useEffect(() => {
    const node = ref.current
    if (!node) return
    const observer = new IntersectionObserver(entries => {
      setActive(previous => {
        let next = previous
        for (const entry of entries) {
          const key = (entry.target as HTMLElement).dataset.section!
          if (entry.isIntersecting && !next.includes(key)) next = next.concat(key).slice(-8)
        }
        return next
      })
    }, {root: node, rootMargin: '200px'})
    for (const section of node.querySelectorAll('[data-section]')) observer.observe(section)
    return () => observer.disconnect()
  }, [data])

  return {data, error, retry, ref, offset, turn, active}
}

interface BrowseSectionsProps {
  category: string
  sections: ReturnType<typeof useBrowseSections>
  selected: BrowseRow[] | undefined
  selectPerson: (person: BrowseRow) => void
}

export function BrowseSections({category, sections, selected, selectPerson}: BrowseSectionsProps) {
  const {route, position, go} = useAppContext()
  const {data, error, retry, ref, offset, turn, active} = sections
  const rows = data?.sections
  const focusIndex = Math.max(0, Math.min((rows?.length ?? 0) - 1,
    (position?.sectionOffset || 0) - (data?.offset ?? 0)))
  const focusSection = rows?.find(section => section.key === position?.section) || rows?.[focusIndex]
  const users = category === 'users'
  const name = users ? 'users' : category === 'stories' ? 'stories' : 'years'
  const hasNext = data && data.offset + (rows?.length ?? 0) < data.total

  return <div className={users ? 'year-sections user-directory' : 'year-sections'}
    ref={ref} data-position="sections" data-offset={offset}>
    {data?.search && <button title="Show all stories" onClick={() => go('/browse/stories')}>{data.search} ×</button>}
    {data?.notice && <p role="status" className="search-notice">{data.notice}</p>}
    {offset > 0 && <button onClick={() => turn(Math.max(0, offset - 48))}>Previous {name}</button>}
    {error && <p role="alert">{error}
      {error !== photoNotFound && <button onClick={retry}>Retry</button>}</p>}
    {rows?.map(section => <section key={`${category}:${route.query}:${section.key}`}
      data-section={section.key} className="year-section" tabIndex={-1}>
      <Rail category={category} section={section} active={active.includes(section.key)}
        selected={selected} selectPerson={selectPerson}
        restoreFocus={!!position?.focusRail && section.key === focusSection?.key} />
    </section>)}
    {data?.note && <p>{data.note}</p>}
    {data && !data.total && !data.note && <p>{users ? 'No users to show' : 'No photos in this category'}</p>}
    {data && (hasNext
      ? <button onClick={() => turn(offset + 48)}>Next {name}</button>
      : <SiteFooter />)}
  </div>
}
