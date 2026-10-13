import { useEffect, useRef } from 'react'
import { useAppContext } from '../AppContext'

export function SearchInput({focus = false}: {focus?: boolean}) {
  const {submitText, openPanel, panel, searchText: text, setSearchText: setText} = useAppContext()
  const ref = useRef<HTMLInputElement>(null)
  useEffect(() => {
    if (focus) ref.current?.focus()
    const keydown = (event: KeyboardEvent) => {
      const editing = (event.target as HTMLElement).closest('input, textarea, select, [contenteditable="true"]')
      if (event.key !== '/' || editing) return
      event.preventDefault()
      if (window.innerWidth < 768) { if (panel !== 'search') openPanel('search') }
      else ref.current?.focus()
    }
    window.addEventListener('keydown', keydown)
    return () => window.removeEventListener('keydown', keydown)
  }, [focus, panel])
  return <form className="search-form" onSubmit={event => {
    event.preventDefault()
    submitText(text)
    ref.current?.blur()
  }}>
    <input ref={ref} aria-label="Search photos, tags, places" value={text}
      placeholder="Search photos, tags, places" onFocus={() => { if (panel !== 'search') openPanel('search') }}
      onChange={event => setText(event.target.value)} />
    <button type="submit">Search</button>
  </form>
}
