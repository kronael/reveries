import { useAppContext } from '../AppContext'
import { SearchInput } from './SearchInput'
import { StatusStrip } from './StatusStrip'

export function NavBar() {
  const {config, route, back, submit, panel, openPanel, disabled, chrome, availablePanels} = useAppContext()
  return <header className={`gallery-bar ${route.viewer && !chrome ? 'chrome-hidden' : ''}`}>
    {route.viewer ? !disabled('nav') && <button className="home-mark" onClick={back}>← Back</button>
      : <button className="home-mark" onClick={() => submit('')}>{config.title}</button>}
    <SearchInput />
    <nav aria-label="Panels">{availablePanels.map(item => <button key={item.id}
      className={`tab tab-${item.id}`} aria-pressed={panel === item.id} onClick={() => openPanel(item.id)}>
      <span aria-hidden="true">{item.icon}</span><span>{item.label}</span>
    </button>)}</nav>
    <StatusStrip />
  </header>
}
