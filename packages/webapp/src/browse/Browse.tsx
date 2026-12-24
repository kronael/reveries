import { Redirect } from '../history'
import { useAppContext } from '../AppContext'
import { toAbsoluteUrl } from '../utils/toAbsoluteUrl'
import { SearchPanel } from '../panels/SearchPanel'
import { SearchInput } from '../navbar/SearchInput'
import { List } from '../list/List'
import { countLabel } from '../utils/format'
import { SiteFooter } from './SiteFooter'
import { Categories } from './Categories'
import { BrowseSections, useBrowseSections } from './BrowseSections'
import { PersonMerge, usePersonMerge } from './PersonMerge'
import { useBrowse } from './useBrowse'

export function Browse() {
  const {route, panel, openPanel, page, disabled, loading, editable, searchText,
    startSelection, selectMode, locationKey} = useAppContext()
  const home = useBrowse('home')
  const categories = (home.data?.categories || []).filter(({key}) => {
    if (key === 'years') return !disabled('date')
    if (key === 'people') return !disabled('people') && !disabled('tag')
    if (key === 'trips') return !disabled('journey') && !disabled('tag')
    if (key === 'places') return !disabled('map')
    return true
  })
  const defaultYears = route.home && !route.query && categories.some(row => row.key === 'years')
  const category = route.category || (defaultYears ? 'years' : '')
  const merge = usePersonMerge(category)
  const sections = useBrowseSections(category)

  if (home.error) return <main className="empty-state" role="alert">{home.error}
    <button onClick={home.retry}>Retry</button></main>
  if (home.data && route.name === 'browse' && !categories.some(row => row.key === route.category))
    return <Redirect to="/" />

  const suggestions = panel === 'search' && <SearchPanel />
  const showCategories = route.name === 'browse' || route.home && (!route.query || disabled('nav'))
  return <main className={`browse ${route.home ? 'browse-home' : ''}`} onClick={event => {
    if (panel === 'search' && !(event.target as Element).closest('.inline-search') &&
      !document.activeElement?.closest('.inline-search')) openPanel(null, true)
  }}>
    {category === 'users' ? <header className="users-heading">
      <h1>Users</h1>
      {window.__homeGallery?.user?.admin && <a href={toAbsoluteUrl('admin/')}>Manage users</a>}
      <p>Show personal tags in Albums, Details and Edit tags.</p>
    </header> : showCategories && <Categories rows={categories} category={category} />}
    {(route.query || suggestions) && route.home &&
      <div className="inline-search"><SearchInput />{suggestions}</div>}
    <PersonMerge merge={merge} merges={sections.data?.merges} />
    {category ? <BrowseSections category={category} sections={sections}
      selected={merge.canMerge ? merge.selected : undefined} selectPerson={merge.selectPerson} />
    : (home.data || route.query) && <>
      <div className="search-caption" data-draft={searchText !== route.query || undefined}>
        <h2>{route.query ? page.title : 'Recent photos'}</h2>
        {!loading && page.total > 0 && <span>{countLabel(page)}</span>}
        {editable && !selectMode && (page.total > 0 || (route.query && loading)) &&
          <button disabled={loading} onClick={startSelection}>Select photos</button>}
      </div>
      <List key={locationKey} />
    </>}
    {!category && route.home && !route.query && window.__homeGallery?.user && <SiteFooter />}
  </main>
}
