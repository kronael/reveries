import { Redirect } from '../history'
import { useAppContext } from '../AppContext'
import { toAbsoluteUrl } from '../utils/toAbsoluteUrl'
import { SearchPanel } from '../panels/SearchPanel'
import { SearchInput } from '../navbar/SearchInput'
import { List } from '../list/List'
import { countLabel } from '../utils/format'
import { Categories } from './Categories'
import { BrowseSections, useBrowseSections } from './BrowseSections'
import { usePersonMerge } from './PersonMerge'
import { People } from './People'
import { useBrowse } from './useBrowse'

export function Browse() {
  const {route, panel, menu, openPanel, page, loading, editable, searchText,
    startSelection, selectMode, locationKey} = useAppContext()
  const home = useBrowse('home', '', 0, route.name === 'browse')
  const categories = home.data?.categories || []
  const available = categories.filter(row => row.key !== 'users' && row.key !== 'all')
  const category = route.category
  const missing = route.name === 'browse' && !!home.data && !categories.some(row => row.key === category)
  const merge = usePersonMerge(category)
  const sections = useBrowseSections(missing || category === 'people' ? '' : category)

  if (route.name === 'browse' && home.error)
    return <main className="empty-state" role="alert">{home.error} <button onClick={home.retry}>Retry</button></main>
  if (missing && available.length) return <Redirect to={`/browse/${available[0].key}`} />

  return <main className="browse" onClick={event => {
    if (panel === 'search' && route.query && !(event.target as Element).closest('.inline-search') &&
      !document.activeElement?.closest('.inline-search')) openPanel(null, true)
  }}>
    {category === 'users' ? <header className="users-heading">
      <h1>Users</h1>
      {window.__homeGallery?.user?.admin && <a href={toAbsoluteUrl('admin/')}>Manage users</a>}
      <p>Turn on Show tags to see a person's own tags in Albums, Details and Edit tags.</p>
    </header> : route.name === 'browse' && !missing && <Categories rows={available} category={category} />}
    {route.search && <div className="inline-search"><SearchInput />{(panel === 'search' || !route.query && !menu) && <SearchPanel />}</div>}
    {missing ? <div className="empty-state"><p>No photos yet.</p></div>
    : category === 'people' ? <People key={route.query} merge={merge} />
    : category ? <BrowseSections category={category} sections={sections} />
    : route.query && <>
      <div className="search-caption" data-draft={searchText !== route.query || undefined}>
        <h2>{page.title}</h2>
        {!loading && page.total > 0 && <span>{countLabel(page)}</span>}
        {editable && !selectMode && (page.total > 0 || loading) &&
          <button disabled={loading} onClick={startSelection}>Select photos</button>}
      </div>
      <List key={locationKey} />
    </>}
  </main>
}
