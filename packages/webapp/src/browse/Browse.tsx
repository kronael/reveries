import { useEffect, useLayoutEffect, useRef, useState } from 'react'
import { href, Redirect } from '../history'
import { useAppContext } from '../AppContext'
import { browse, changePersonMerge, followUser } from '../api/api'
import type { BrowsePage, BrowseRow } from '../api/models'
import { photosPath, viewerPath } from '../routes'
import { getHigherPreviewUrl } from '../utils/preview'
import { toAbsoluteUrl } from '../utils/toAbsoluteUrl'
import { SearchPanel } from '../panels/SearchPanel'
import { SearchInput } from '../navbar/SearchInput'
import { List } from '../list/List'
import { countLabel, plural } from '../utils/format'
import { Icon } from '../navbar/Icon'
import { SiteFooter } from './SiteFooter'

let running = 0
const queue: (() => void)[] = []
function load(category: string, section: string, offset: number,
  around: string, signal: AbortSignal, query: string) {
  return new Promise<BrowsePage>((resolve, reject) => {
    const start = () => {
      if (signal.aborted) { reject(new DOMException('Aborted', 'AbortError')); next(); return }
      running++
      browse(category, section, offset, around, signal, query).then(resolve, reject)
        .finally(() => { running--; next() })
    }
    function next() { if (running < 4) queue.shift()?.() }
    if (running < 4) start()
    else queue.push(start)
  })
}

function useBrowse(category: string, section = '', offset = 0, enabled = true, around = '') {
  const [data, setData] = useState<BrowsePage | null>(null)
  const [error, setError] = useState('')
  const [retry, setRetry] = useState(0)
  const {refresh, route} = useAppContext()
  const query = category === 'home' ? '' : route.query
  useEffect(() => setData(null), [category, section, enabled, query])
  useEffect(() => {
    if (!enabled) { setData(null); return }
    const controller = new AbortController()
    setError('')
    load(category, section, offset, around, controller.signal, query)
      .catch(reason => {
        if (reason.status !== 404 || !around) throw reason
        return load(category, section, offset, '', controller.signal, query)
          .then(data => data.total && !(section ? data.groups : data.sections)?.length
            ? load(category, section, Math.max(0, data.total - 48), '', controller.signal, query) : data)
      }).then(data => { if (!controller.signal.aborted) setData(data) })
      .catch(reason => { if (reason.name !== 'AbortError') setError(reason.message) })
    return () => controller.abort()
  }, [category, section, offset, enabled, retry, refresh, around, query])
  return {data, error, retry: () => setRetry(value => value + 1)}
}

interface CategoriesProps {
  rows: BrowseRow[]
  category: string
}

function Categories({rows, category}: CategoriesProps) {
  const {route, go, position, locationKey, finishRestore} = useAppContext()
  const ref = useRef<HTMLElement>(null)
  const focused = useRef('')
  useLayoutEffect(() => {
    if (focused.current === locationKey) return
    const button = Array.from(ref.current!.querySelectorAll<HTMLElement>('[data-focus]'))
      .find(node => node.dataset.focus === position?.focus)
    if (button) { button.focus({preventScroll: true}); focused.current = locationKey; finishRestore() }
  }, [rows, locationKey])
  return <nav ref={ref} className="categories" data-position="categories" aria-label="Photo categories">{rows.filter(row => row.key !== 'users').map(row =>
    <button key={row.key} data-focus={`category:${row.key}`} aria-current={category === row.key ? 'page' : undefined}
      onClick={() => go(row.key === 'all' ? photosPath(route.category ? route.query : row.query) :
        row.key === 'years' && !(route.category && route.query) ? '/' :
          `/browse/${row.key}${route.category && route.query ? `?${new URLSearchParams({q: route.query})}` : ''}`)}>
      {row.title}
    </button>)}</nav>
}

interface RailProps {
  category: string
  section: BrowseRow
  active: boolean
  selected?: BrowseRow[]
  selectPerson: (person: BrowseRow) => void
  restoreFocus: boolean
}

function Rail({category, section, active, restoreFocus, selected, selectPerson}: RailProps) {
  const {go, position, finishRestore, disabled, refresh, refreshAll} = useAppContext()
  const user = window.__homeGallery?.user
  const similar = category.startsWith('similar:')
  const [followError, setFollowError] = useState('')
  const [followed, setFollowed] = useState(() => !!user?.follows?.includes(section.key))
  function follow(username: string, checked: boolean) {
    setFollowError('')
    setFollowed(checked)
    followUser(username, checked).then(() => {
      const others = (user!.follows ?? []).filter(name => name !== username)
      user!.follows = checked ? [...others, username] : others
      refreshAll()
    }).catch(reason => {
      setFollowed(!checked)
      setFollowError(reason.message)
    })
  }
  const ref = useRef<HTMLDivElement>(null)
  const key = `rail:${section.key}`
  const [offset, setOffset] = useState(() => {
    if (position?.rails[key]) return Math.floor(position.rails[key].offset / 48) * 48
    const left = position?.scroll[key] || 0
    const width = category === 'users' ? 192 + (window.innerWidth < 768 ? 12 : 16) :
      window.innerWidth < 768 ? (window.innerWidth - 32) * .82 + 12 : 276
    return Math.max(0, Math.floor(left / width / 48) * 48)
  })
  const total = useRef(0)
  const step = useRef(276)
  const measured = useRef({width: 0, index: 0})
  const [layout, setLayout] = useState({step: 276, overflow: false})
  const restored = useRef(false)
  const lastRefresh = useRef(refresh)
  if (lastRefresh.current !== refresh) { restored.current = false; lastRefresh.current = refresh }
  const pendingLeft = useRef<number | null>(null)
  const {data, error, retry} = useBrowse(category, section.key, offset, active,
    !restored.current ? position?.rails[key]?.key || '' : '')
  useEffect(() => { if (!active) restored.current = false }, [active])
  if (data) total.current = data.total
  useLayoutEffect(() => {
    const node = ref.current!
    const measure = () => {
      const card = node.querySelector<HTMLElement>('.group-card')
      if (!card) return
      const prior = step.current
      const resized = measured.current.width !== node.clientWidth
      const index = resized ? measured.current.index :
        Math.round(node.scrollLeft / prior)
      step.current = card.getBoundingClientRect().width +
        (window.innerWidth < 768 ? 12 : 16)
      if (prior === step.current && resized) node.scrollLeft = index * step.current
      measured.current.width = node.clientWidth
      measured.current.index = index
      const overflow = node.scrollWidth > node.clientWidth + 2
      setLayout(previous => previous.step === step.current && previous.overflow === overflow
        ? previous : {step: step.current, overflow})
    }
    measure()
    const observer = new ResizeObserver(measure)
    observer.observe(node)
    if (pendingLeft.current != null && data && data.offset === offset) {
      const next = Math.max(0, Math.floor(pendingLeft.current / step.current) - 2)
      if (next < offset || next >= offset + 40) setOffset(next)
      else {
        node.scrollLeft = pendingLeft.current
        pendingLeft.current = null
        node.style.scrollSnapType = ''
      }
    }
    if (!restored.current && data) {
      const saved = position?.rails[key]
      if (saved) {
        if (data.offset !== offset) setOffset(data.offset)
        const index = data.groups?.findIndex(group => group.key === saved.key) ?? -1
        node.scrollLeft = (index >= 0 ? data.offset + index : saved.offset) * step.current - saved.delta
      }
      if (restoreFocus) {
        const cards = Array.from(node.querySelectorAll<HTMLElement>('[data-group]'))
        const index = Math.max(0, Math.min(cards.length - 1, (position?.rails[key]?.offset || 0) - data.offset))
        ;(cards.find(card => card.dataset.group === position?.focus) || cards[index])?.focus({preventScroll: true})
      }
      restored.current = true
      if (restoreFocus) finishRestore()
    }
    return () => observer.disconnect()
  }, [data])
  useLayoutEffect(() => {
    const node = ref.current!
    node.scrollLeft = measured.current.index * layout.step
    if (pendingLeft.current != null) pendingLeft.current = node.scrollLeft
  }, [layout.step])
  function shift(direction: number) {
    const node = ref.current!
    const cards = Math.max(1, Math.floor(node.clientWidth / step.current))
    node.scrollLeft = Math.max(0, Math.round(node.scrollLeft / step.current) *
      step.current + direction * cards * step.current)
  }
  return <>
    <div className="rail-heading">
      {category === 'users' ? <>
        <div className="user-identity">
          {section.cover && <img className="avatar"
            src={toAbsoluteUrl(`files/${section.cover}`)} alt="" />}
          <div>
            <h2>{section.title}</h2>
            <span>{plural(section.count, 'tagged photo')}</span>
          </div>
        </div>
        {section.key !== user?.username && <label>
          <input type="checkbox" checked={followed} aria-label={`Show tags for ${section.title}`}
            onChange={event => follow(section.key, event.target.checked)} /> Show tags
        </label>}
      </> : <>
        {(similar || !disabled('date')) && <h2>{section.title}</h2>}
        <span>{plural(section.count, 'item')}</span>
        {similar && <a href={href(photosPath(section.query))}
          aria-label={`Open all ${section.count} from ${section.title}`}
          onClick={event => { event.preventDefault(); go(photosPath(section.query)) }}>Open all</a>}
      </>}
      {followError && <span role="alert">{followError}</span>}
      {layout.overflow && <div className="rail-buttons"><button className="icon"
        aria-label={`Previous groups in ${section.title}`}
        title={`Previous groups in ${section.title}`} onClick={() => shift(-1)}>
        <Icon name="back" /></button>
      <button className="icon" aria-label={`Next groups in ${section.title}`} title={`Next groups in ${section.title}`}
        onClick={() => shift(1)}><Icon name="next" /></button></div>}
    </div>
    {error && <p role="alert">{error} <button onClick={retry}>Retry</button></p>}
    <div ref={ref} className="group-rail" data-position={key} aria-label={`${section.title} groups`}
      onScroll={event => {
        if (event.currentTarget.clientWidth !== measured.current.width || layout.step !== step.current) return
        measured.current.index = Math.round(event.currentTarget.scrollLeft / step.current)
        if (pendingLeft.current != null) { pendingLeft.current = event.currentTarget.scrollLeft; return }
        const next = Math.max(0, Math.floor(event.currentTarget.scrollLeft / step.current) - 2)
        if (next < offset || next >= offset + 40) {
          pendingLeft.current = event.currentTarget.scrollLeft
          event.currentTarget.style.scrollSnapType = 'none'
          setOffset(next)
        }
      }}>
      <div className="rail-space" style={{width: (data?.offset ?? offset) * layout.step}} />
      {data?.groups?.map(group => {
        const cover = group.covers[0]
        const size = group.covers.length > 1 ? 320 : 512
        const selectable = selected !== undefined && group.kind === 'person'
        const marked = !!selected?.some(row => row.key === group.key)
        const Card = selectable ? 'button' : 'a'
        const photo = group.kind === 'photo'
        const to = photo ? viewerPath(group.key, group.query) : photosPath(group.query)
        return <Card className="group-card" key={group.key} data-group={group.key}
          data-offset={data.offset + data.groups!.indexOf(group)}
          href={selectable ? undefined : href(to)}
          aria-label={photo ? `Open photo from ${group.title}` : undefined}
          aria-pressed={selectable ? marked : undefined}
          disabled={selectable && !marked && selected.length === 2}
          onClick={event => {
            event.preventDefault()
            if (selectable) selectPerson(group)
            else go(to)
          }}>
          {group.face ? <div className="group-cover face" style={{
            backgroundImage: cover ? `url(${toAbsoluteUrl(`files/${cover.previews.at(-1)}`)})` : undefined,
            backgroundSize: group.face.size, backgroundPosition: group.face.position,
          }} /> : <div className="group-cover" data-count={group.covers.length}>
            {group.covers.map(cell => <img key={cell.id} data-id={cell.id} alt="" loading="lazy"
              src={getHigherPreviewUrl(cell.previews, size) || undefined} />)}</div>}
          {!photo && <><strong>{group.title}</strong>{' '}
            <small>{group.kind === 'folder' ? 'Folder · ' : group.kind === 'tag' ? 'Tag · ' : ''}
              {plural(group.count, 'item')}</small></>}
        </Card>
      })}
      {!data && !error && <div className="group-card"><div className="group-cover" />
        <span role="status" className={similar ? 'sr-only' : undefined}>Loading groups…</span></div>}
      <div className="rail-space" style={{width: data ?
        Math.max(0, data.total - data.offset - (data.groups?.length || 0)) * layout.step :
        Math.max(0, total.current - offset - 1) * layout.step}} />
    </div>
  </>
}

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
