import { useAppContext } from '../AppContext'
import { useSuggestions } from './useSuggestions'
import type { Suggestion } from '../api/models'

export function SearchPanel() {
  const {submit, submitText, openPanel, disabled, route, searchText: text, setSearchText: setText} = useAppContext()
  const {data, error} = useSuggestions(text, route.name === 'years' ? 1000 : 12)
  function rows(label: string, items: Suggestion[]) {
    return <section><h3>{label}</h3><div className="chips">{items.map(row =>
      <button key={row.query} onClick={() => submit(row.query)} title={row.path}>
        {row.path ? `▱ ${row.path.split('/').pop()}` : row.name || row.year} <small>{row.count}</small>
      </button>)}</div></section>
  }
  return <>
    <form onSubmit={event => { event.preventDefault(); submitText(text) }}>
      <input aria-label="Search suggestions" placeholder="Search by meaning or filter suggestions"
        value={text} onChange={event => setText(event.target.value)} />
      <button type="submit">Search by meaning</button>
    </form>
    {error && <p role="alert">{error}</p>}
    {!data && !error && <p role="status">Loading suggestions…</p>}
    {data && <>
      {!disabled('tag') && rows('Tags', data.tags)}
      {!disabled('tag') && <button onClick={() => openPanel('tag')}>All tags</button>}
      {rows('Directories', data.directories)}
      {!disabled('date') && rows('Years', route.name === 'years' ? data.years : data.years.slice(0, 8))}
      {!disabled('map') && rows('Places', data.places)}
      {!disabled('video') && <button onClick={() => submit(data.videos.query)}>Videos {data.videos.count}</button>}
    </>}
  </>
}
