import { useEffect, useLayoutEffect, useRef, useState } from 'react'
import { Redirect } from '../history'
import { useAppContext } from '../AppContext'
import { changePersonMerge } from '../api/api'
import type { BrowseRow } from '../api/models'
import { toAbsoluteUrl } from '../utils/toAbsoluteUrl'
import { SearchPanel } from '../panels/SearchPanel'
import { SearchInput } from '../navbar/SearchInput'
import { List } from '../list/List'
import { countLabel } from '../utils/format'
import { SiteFooter } from './SiteFooter'
import { Categories } from './Categories'
import { Rail } from './Rail'
import { useBrowse } from './useBrowse'

export function Browse() {
  const {route, panel, openPanel, page, position, disabled, loading, editable, searchText,
    startSelection, selectMode, refresh, refreshAll, locationKey} = useAppContext()
  const home = useBrowse('home')
  const categories = (home.data?.categories || []).filter(row =>
    !(row.key === 'years' && disabled('date') || row.key === 'people' &&
      (disabled('people') || disabled('tag')) || row.key === 'trips' &&
      (disabled('journey') || disabled('tag')) || row.key === 'places' && disabled('map')))
  const category = route.category || (route.home && !route.query &&
    categories.some(row => row.key === 'years') ? 'years' : '')
  const [selected, setSelected] = useState<BrowseRow[]>()
  const [mergeError, setMergeError] = useState('')
  const [savingMerge, setSavingMerge] = useState(false)
  const canMerge = category === 'people' && editable && !!window.__homeGallery?.user
  useEffect(() => { setSelected(undefined); setMergeError('') }, [category, route.query])
  function selectPerson(person: BrowseRow) {
    setSelected(rows => rows?.some(row => row.key === person.key)
      ? rows.filter(row => row.key !== person.key) : [...rows || [], person].slice(0, 2))
  }
  async function saveMerge(change: Parameters<typeof changePersonMerge>[0]) {
    setSavingMerge(true)
    setMergeError('')
    try {
      await changePersonMerge(change)
      setSelected(undefined)
      refreshAll()
    } catch (reason) { setMergeError((reason as Error).message) }
    finally { setSavingMerge(false) }
  }
  const [offset, setOffset] = useState(position?.sectionOffset || 0)
  const sectionRestored = useRef(false)
  const lastRefresh = useRef(refresh)
  if (lastRefresh.current !== refresh) { sectionRestored.current = false; lastRefresh.current = refresh }
  const sections = useBrowse(category, '', offset, !!category,
    !sectionRestored.current ? position?.section || '' : '')
  const ref = useRef<HTMLDivElement>(null)
  const [active, setActive] = useState<string[]>([])
  useLayoutEffect(() => {
    const node = ref.current
    if (!node || !sections.data) return
    const restore = () => {
      if (!position?.section) return
      const rows = Array.from(node.querySelectorAll<HTMLElement>('[data-section]'))
      const section = rows.find(section => section.dataset.section === position?.section) ||
        rows[Math.max(0, Math.min(rows.length - 1, (position?.sectionOffset || 0) - sections.data!.offset))]
      if (section) node.scrollTop += section.getBoundingClientRect().top -
        node.getBoundingClientRect().top - (position?.sectionDelta || 0)
    }
    restore()
    if (!sectionRestored.current && position?.section && sections.data.offset !== offset)
      setOffset(sections.data.offset)
    sectionRestored.current = true
    const observer = new ResizeObserver(restore)
    observer.observe(node)
    return () => observer.disconnect()
  }, [sections.data])
  useEffect(() => {
    setOffset(position?.sectionOffset || 0)
    setActive([])
    sectionRestored.current = false
  }, [category])
  useEffect(() => {
    if (!ref.current) return
    const observer = new IntersectionObserver(entries => {
      setActive(previous => {
        let next = previous
        for (const entry of entries) {
          const key = (entry.target as HTMLElement).dataset.section!
          if (entry.isIntersecting && !next.includes(key)) next = next.concat(key).slice(-8)
        }
        return next
      })
    }, {root: ref.current, rootMargin: '200px'})
    ref.current.querySelectorAll('[data-section]').forEach(node => observer.observe(node))
    return () => observer.disconnect()
  }, [sections.data])
  if (home.error) return <main className="empty-state" role="alert">{home.error}
    <button onClick={home.retry}>Retry</button></main>
  if (home.data && route.name === 'browse' && !categories.some(row => row.key === route.category))
    return <Redirect to="/" />
  const focusSection = sections.data?.sections?.find(section => section.key === position?.section) ||
    sections.data?.sections?.[Math.max(0, Math.min(sections.data.sections.length - 1,
      (position?.sectionOffset || 0) - sections.data.offset))]
  const suggestions = panel === 'search' && <SearchPanel />
  return <main className={`browse ${route.home ? 'browse-home' : ''}`} onClick={event => {
    const inside = (node: Element | null) => !!node?.closest('.inline-search')
    if (panel === 'search' && !inside(event.target as Element) && !inside(document.activeElement)) openPanel(null, true)
  }}>
    {category === 'users' ? <header className="users-heading">
      <h1>Users</h1>
      {window.__homeGallery?.user?.admin && <a href={toAbsoluteUrl('admin/')}>Manage users</a>}
      <p>Show personal tags in Albums, Details and Edit tags.</p>
    </header> : (route.name === 'browse' || route.home && (!route.query || disabled('nav'))) && <Categories rows={categories} category={category} />}
    {(route.query || suggestions) && route.home && <div className="inline-search"><SearchInput />{suggestions}</div>}
    {canMerge && <div className="person-merge">
      {selected ? <>
        <span>{selected.length ? selected.map(row => row.title).join(' + ') : 'Choose two people'}</span>
        <button className="primary" disabled={selected.length !== 2 || savingMerge}
          onClick={() => saveMerge({left: selected[0].key, right: selected[1].key})}>Merge selected people</button>
        <button disabled={savingMerge} onClick={() => setSelected(undefined)}>Cancel</button>
      </> : <button onClick={() => setSelected([])}>Merge people</button>}
      {sections.data?.merges?.map(merge => <button key={merge.id} disabled={savingMerge}
        onClick={() => saveMerge({undo: merge.id})}>Undo merge · {merge.title}</button>)}
      {mergeError && <span role="alert">{mergeError}</span>}
    </div>}
    {!category ? (home.data || route.query) && <>
      <div className="search-caption" data-draft={searchText !== route.query || undefined}><h2>{route.query ? page.title : 'Recent photos'}</h2>
        {!loading && page.total > 0 && <span>{countLabel(page)}</span>}
        {editable && !selectMode && (page.total > 0 || (route.query && loading)) &&
          <button disabled={loading} onClick={startSelection}>Select photos</button>}
      </div><List key={locationKey} />
    </> : <div className={category === 'users' ? 'year-sections user-directory' : 'year-sections'} ref={ref} data-position="sections" data-offset={offset}>
      {offset > 0 && <button onClick={() => setOffset(Math.max(0, offset - 48))}>Previous {category === 'users' ? 'users' : 'years'}</button>}
      {sections.error && <p role="alert">{sections.error}
        <button onClick={sections.retry}>Retry</button></p>}
      {sections.data?.sections?.map(section => <section key={`${category}:${route.query}:${section.key}`}
        data-section={section.key} className="year-section">
        <Rail category={category} section={section} active={active.includes(section.key)}
          selected={canMerge ? selected : undefined} selectPerson={selectPerson}
          restoreFocus={!!position?.focusRail && section.key === focusSection?.key} />
      </section>)}
      {sections.data?.note && <p>{sections.data.note}</p>}
      {sections.data && !sections.data.total && <p>{category === 'users' ? 'No users to show' : 'No photos in this category'}</p>}
      {sections.data && (sections.data.offset + (sections.data.sections?.length ?? 0) < sections.data.total
        ? <button onClick={() => setOffset(offset + 48)}>Next {category === 'users' ? 'users' : 'years'}</button>
        : <SiteFooter />)}
    </div>}
    {!category && route.home && !route.query && window.__homeGallery?.user && <SiteFooter />}
  </main>
}
