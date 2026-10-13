import { useAppContext } from '../AppContext'
import { SearchInput } from './SearchInput'
import { panels } from '../panels/registry'

export function NavBar() {
  const {config, route, back, submit, selected, setSelected, panel, openPanel, disabled, chrome} = useAppContext()
  const visible = panels.filter(item => !disabled(item.id) &&
    (item.id !== 'info' || route.viewer && !disabled('detail')))
  return <header className={`gallery-bar ${route.viewer && !chrome ? 'chrome-hidden' : ''}`}>
    {route.viewer ? !disabled('nav') && <button onClick={back}>← Back</button>
      : <button onClick={() => submit('')}>{config.title}</button>}
    <SearchInput />
    <nav aria-label="Panels">{visible.map(item => <button key={item.id}
      aria-pressed={panel === item.id} onClick={() => openPanel(item.id)}>
      <span aria-hidden="true">{item.icon}</span> {item.label}
    </button>)}</nav>
    {(route.query || selected.size > 0) && <div className="status-strip">
      {route.query && <><span>{route.query}</span><button onClick={() => submit('', panel === 'tag')}>Clear search</button></>}
      {selected.size > 0 && <><span>{selected.size} selected</span><button onClick={() => setSelected(new Set())}>Clear selection</button></>}
    </div>}
  </header>
}
