import { useAppContext } from '../AppContext'
import { active, rows } from '../keys'

export function HelpPanel() {
  const app = useAppContext()
  return <dl className="shortcuts">{rows.filter(row => active(row, app)).map(row => <div key={row.label}>
    <dt>{row.keys.map(key => <kbd key={key}>{key}</kbd>)}</dt><dd>{row.label}</dd>
  </div>)}</dl>
}
