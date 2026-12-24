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

/** Plain words without their punctuation, so that a sort order or a map area can join them. */
function plainWords(text: string) {
  return /[:=<>~"]|\(.*\)/.test(text) ? text : text.replace(/[^\p{L}\p{N}\p{M}._@/#'-]+/gu, ' ').trim()
}

export function SearchInput() {
  const {submit, openPanel, panel, route, searchText: text, setSearchText: setText, home,
    locationKey} = useAppContext()
  const ref = useRef<HTMLInputElement>(null)
  const lookup = useRef(0)
  useEffect(() => { lookup.current++ }, [locationKey])
  useEffect(() => () => { lookup.current++ }, [])
  useEffect(() => {
    if (panel === 'search') ref.current?.focus()
  }, [panel])
  return <form className="search-form" onSubmit={event => {
    event.preventDefault()
    ref.current?.blur()
    const mine = ++lookup.current
    void personalTagQuery(text).then(found => { if (mine === lookup.current) submit(found || plainWords(text)) })
  }}>
    <input ref={ref} aria-label="Search photos, tags, places" value={text}
      placeholder="Search" onFocus={() => { if (panel !== 'search') openPanel('search', true) }}
      onChange={event => setText(event.target.value)} />
    <button type="submit">Search</button>
    {!route.context && <button type="button" aria-label="Clear search"
      onClick={() => { lookup.current++; openPanel(null); home() }}>×</button>}
  </form>
}
