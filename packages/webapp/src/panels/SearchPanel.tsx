import { href } from '../history'
import { useAppContext } from '../AppContext'
import { useSuggestions } from './useSuggestions'
import { searchPath } from '../routes'
import { plural } from '../utils/format'
import { toAbsoluteUrl } from '../utils/toAbsoluteUrl'
import type { Suggestion } from '../api/models'

export function SearchPanel() {
  const {submit, disabled, searchText} = useAppContext()
  const {data, error} = useSuggestions(searchText, 12)
  function chip(row: Suggestion, label: string) {
    return <button key={row.query} aria-label={label} onClick={() => submit(row.query)}>
      {label} <small>{row.count}</small></button>
  }
  function rows(label: string, items: Suggestion[]) {
    const shown = items.filter(row => row.count > 0)
    if (!shown.length) return null
    return <section><h3>{label}</h3><div className="chips">
      {shown.map(row => chip(row, row.name || String(row.year)))}</div></section>
  }
  const folders = data?.directories.filter(row => row.count > 0) || []
  return <>
    <p className="sr-only">Describe a photo, or choose a tag, folder or date.</p>
    {error && <p role="alert">{error}</p>}
    {!data && !error && <p role="status">Loading suggestions…</p>}
    {data && <>
      {!disabled('tag') && rows('Tags', data.tags)}
      {folders.length > 0 && <section><h3>Folders</h3><div className="group-rail suggestion-rail">
        {folders.map(row => <a key={row.query} className="group-card" href={href(searchPath(row.query))}
          aria-label={row.path} title={row.path}
          onClick={event => { event.preventDefault(); submit(row.query) }}>
          <div className="group-cover">{row.cover &&
            <img src={toAbsoluteUrl(`files/${row.cover}`)} alt="" />}</div>
          <strong>{row.path!.split('/').pop()}</strong>{' '}
          <small>{plural(row.count, 'item')}</small>
        </a>)}</div></section>}
      {!disabled('date') && rows('Years', data.years)}
      {!disabled('map') && rows('Places', data.places)}
      {!disabled('video') && data.videos.count > 0 &&
        <div className="chips">{chip(data.videos, 'Videos')}</div>}
    </>}
  </>
}
