import { useEffect } from 'react'
import { useAppContext } from '../AppContext'
import { SearchInput } from './SearchInput'
import { StatusStrip } from './StatusStrip'
import { Menu } from './Menu'

export function NavBar() {
  const {config, route, back, panel, openPanel, disabled, chrome, phone,
    canSearch, selectMode, selected, setSelected, page, menu, setMenu} = useAppContext()
  useEffect(() => {
    const keydown = (event: KeyboardEvent) => {
      if (event.key === 'Escape' && menu) {
        setMenu(false)
        event.preventDefault()
      }
      if (event.key !== '/' || !canSearch || selectMode || (event.target as HTMLElement)
        .closest('input, textarea, select, [contenteditable="true"]')) return
      event.preventDefault()
      if (panel !== 'search') openPanel('search')
      else document.querySelector<HTMLInputElement>('.search-form input')?.focus()
    }
    window.addEventListener('keydown', keydown)
    return () => window.removeEventListener('keydown', keydown)
  }, [panel, canSearch, selectMode, menu])
  if (selectMode && panel === 'tag') return null
  return <header className={`gallery-bar ${route.viewer && !chrome ? 'chrome-hidden' : ''}`}>
    {route.viewer ? !disabled('nav') && !route.shared && <button className="home-mark" onClick={back}>← Back</button>
      : <span className="home-mark">{config.title}</span>}
    {route.shared && <span>Single photo</span>}
    {selectMode ? <div className="selection-actions">
      <span role="status">{selected.size} selected</span>
      <button disabled={!selected.size} onClick={() => openPanel('tag')}>Edit tags</button>
      <button onClick={() => setSelected(new Set(page.items.map(item => item.id)))}>Select all loaded</button>
      {selected.size > 0 && <button onClick={() => setSelected(new Set())}>Clear selection</button>}
      <button onClick={() => openPanel(null)}>Done</button>
    </div> : <>
      {canSearch && (phone ? <button className="search-toggle" aria-expanded={panel === 'search'}
        onClick={() => openPanel('search')}>Search</button> : <SearchInput />)}
      <Menu />
    </>}
    {!route.viewer && !selectMode && <StatusStrip />}
  </header>
}
