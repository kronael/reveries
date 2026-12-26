import { href } from '../history'
import { useAppContext } from '../AppContext'
import { useSuggestions } from './useSuggestions'
import { searchPath } from '../routes'
import { plural, tagNames } from '../utils/format'
import { toAbsoluteUrl } from '../utils/toAbsoluteUrl'
import type { Suggestion } from '../api/models'

export function SearchPanel() {
  const {submit, searchText} = useAppContext()
  const {data, error} = useSuggestions(searchText, 12)
  function chip(row: Suggestion, label: string) {
    return <button key={row.query} aria-label={label} onClick={() => submit(row.query)}>
      {label} <small>{row.count}</small></button>
  }
  const tagName = tagNames(data?.tags.map(row => row.name!))
  function rows(label: string, items: Suggestion[], name = (row: Suggestion) => row.name || String(row.year)) {
    const shown = items.filter(row => row.count > 0)
    if (!shown.length) return null
    return <section><h3>{label}</h3><div className="chips">
      {shown.map(row => chip(row, name(row)))}</div></section>
  }
  const folders = data?.directories.filter(row => row.count > 0) || []
  return <>
    <p className="sr-only">Describe a photo, or choose a tag, folder or date.</p>
    {error && <p role="alert">{error}</p>}
    {!data && !error && <p role="status">Loading suggestions…</p>}
    {data && <>
      {rows('Tags', data.tags, row => tagName(row.name!))}
      {folders.length > 0 && <section><h3>Folders</h3><div className="group-rail suggestion-rail">
        {folders.map(row => <a key={row.query} className="group-card" href={href(searchPath(row.query))}
          aria-label={row.path} title={row.path}
          onClick={event => { event.preventDefault(); submit(row.query) }}>
          <div className="group-cover">{row.cover &&
            <img src={toAbsoluteUrl(`files/${row.cover}`)} alt="" />}</div>
          <strong>{row.path!.split('/').pop()}</strong>{' '}
          <small>{plural(row.count, 'item')}</small>
        </a>)}</div></section>}
      {rows('Years', data.years)}
      {rows('Places', data.places)}
      {data.videos.count > 0 &&
        <div className="chips">{chip(data.videos, 'Videos')}</div>}
    </>}
  </>
}
