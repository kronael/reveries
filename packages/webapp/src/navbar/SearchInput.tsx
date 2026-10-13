import { useEffect, useRef } from 'react'
import { useAppContext } from '../AppContext'

export function SearchInput({focus = false}: {focus?: boolean}) {
  const {submit, openPanel, panel, route, phone, searchText: text, setSearchText: setText} = useAppContext()
  const ref = useRef<HTMLInputElement>(null)
  useEffect(() => {
    if (panel === 'search') ref.current?.focus()
  }, [panel])
  return <form className="search-form" onSubmit={event => {
    event.preventDefault()
    submit(text)
    ref.current?.blur()
  }}>
    <input ref={ref} autoFocus={focus} aria-label="Search photos, tags, places" value={text}
      placeholder="Search photos, tags, places" onFocus={() => { if (panel !== 'search') openPanel('search') }}
      onChange={event => setText(event.target.value)} />
    <button type="submit">Search</button>
    {route.query && !route.context && (!phone || route.viewer) && <button type="button" aria-label="Clear search"
      onClick={() => submit('')}>×</button>}
  </form>
}
