import { useEffect, useRef } from 'react'
import { suggestions } from '../api/api'
import { useAppContext } from '../AppContext'

/** The query of the one personal tag a short name, as typed when tagging, stands for. */
async function personalTagQuery(text: string) {
  const name = text.trim()
  if (!name) return ''
  try {
    const found = (await suggestions(name, '', 1000)).tags
      .filter(tag => tag.name?.startsWith('@') && tag.name.slice(tag.name.indexOf('/') + 1) === name)
    return found.length === 1 ? found[0].query : ''
  } catch {
    return ''
  }
}

export function SearchInput() {
  const {submit, openPanel, panel, route, searchText: text, setSearchText: setText, home} = useAppContext()
  const ref = useRef<HTMLInputElement>(null)
  useEffect(() => {
    if (panel === 'search') ref.current?.focus()
  }, [panel])
  return <form className="search-form" onSubmit={event => {
    event.preventDefault()
    ref.current?.blur()
    void personalTagQuery(text).then(found => submit(found || text))
  }}>
    <input ref={ref} aria-label="Search photos, tags, places" value={text}
      placeholder="Search" onFocus={() => { if (panel !== 'search') openPanel('search') }}
      onChange={event => setText(event.target.value)} />
    <button type="submit">Search</button>
    {!route.context && <button type="button" aria-label="Clear search"
      onClick={() => { openPanel(null); home() }}>×</button>}
  </form>
}
