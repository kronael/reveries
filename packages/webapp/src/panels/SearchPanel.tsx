import { useAppContext } from '../AppContext'
import { useSuggestions } from './useSuggestions'
import { SearchInput } from '../navbar/SearchInput'
import { toAbsoluteUrl } from '../utils/toAbsoluteUrl'
import type { Suggestion } from '../api/models'

export function SearchPanel() {
  const {submit, disabled, phone, searchText} = useAppContext()
  const {data, error} = useSuggestions(searchText, 1000)
  function rows(label: string, items: Suggestion[]) {
    if (!items.length) return null
    return <section><h3>{label}</h3><div className="chips">{items.map(row =>
      <button key={row.query} onClick={() => submit(row.query)} title={row.path}
        aria-label={row.path || row.name || String(row.year)}>
        {row.cover && <img src={toAbsoluteUrl(`files/${row.cover}`)} alt="" />}
        {row.path ? `▱ ${row.path.split('/').pop()}` : row.name || row.year} <small>{row.count}</small>
      </button>)}</div></section>
  }
  return <>
    {phone && <SearchInput focus />}
    <p>Describe a photo, or choose a tag, folder or date.</p>
    {error && <p role="alert">{error}</p>}
    {!data && !error && <p role="status">Loading suggestions…</p>}
    {data && <>
      {!disabled('tag') && rows('Tags', data.tags)}
      {rows('Folders', data.directories)}
      {!disabled('date') && rows('Years', data.years)}
      {!disabled('map') && rows('Places', data.places)}
      {!disabled('video') && <button onClick={() => submit(data.videos.query)}>Videos {data.videos.count}</button>}
    </>}
  </>
}
