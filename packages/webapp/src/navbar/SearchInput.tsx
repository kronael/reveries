import { useEffect, useRef } from 'react'
import { useAppContext } from '../AppContext'

export function SearchInput() {
  const {submit, openPanel, panel, route, searchText: text, setSearchText: setText, home} = useAppContext()
  const ref = useRef<HTMLInputElement>(null)
  useEffect(() => {
    if (panel === 'search') ref.current?.focus()
  }, [panel])
  return <form className="search-form" onSubmit={event => {
    event.preventDefault()
    ref.current?.blur()
    submit(text)
  }}>
    <input ref={ref} aria-label="Search photos, tags, places" value={text}
      placeholder="Search" onFocus={() => { if (panel !== 'search') openPanel('search') }}
      onChange={event => setText(event.target.value)} />
    <button type="submit">Search</button>
    {!route.context && <button type="button" aria-label="Clear search"
      onClick={() => { openPanel(null); home() }}>×</button>}
  </form>
}
