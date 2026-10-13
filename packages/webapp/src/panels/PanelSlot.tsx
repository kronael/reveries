import { useAppContext } from '../AppContext'
import { Details } from '../single/Details'
import { SearchPanel } from './SearchPanel'
import { TagPanel } from './TagPanel'
import { panels } from './registry'

export function PanelSlot() {
  const {panel, openPanel, disabled, route} = useAppContext()
  const item = panels.find(item => item.id === panel)
  if (!item || disabled(item.id) || item.id === 'info' && (!route.viewer || disabled('detail'))) return null
  return <aside aria-label={`${item.label} panel`} className="panel">
    <div className="panel-heading"><h2>{item.label}</h2>
      <button aria-label={`Close ${item.label}`} onClick={() => openPanel(null)}>×</button></div>
    {panel === 'search' && <SearchPanel />}
    {panel === 'tag' && <TagPanel />}
    {panel === 'info' && <Details />}
  </aside>
}
