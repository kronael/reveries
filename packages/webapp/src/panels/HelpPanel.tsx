import { useAppContext } from '../AppContext'
import { active, rows } from '../keys'

const signs: Record<string, string> = {Escape: 'Esc', MediaPlayPause: 'Play key',
  ArrowLeft: '←', ArrowRight: '→', ArrowUp: '↑', ArrowDown: '↓'}

export function HelpPanel() {
  const app = useAppContext()
  const listed: {keys: string[], label: string}[] = []
  for (const row of rows.filter(row => active(row, app))) {
    const same = listed.find(other => other.keys.join() === row.keys.join())
    if (same) same.label += `, then ${row.label[0].toLowerCase()}${row.label.slice(1)}`
    else listed.push({keys: row.keys, label: row.label})
  }
  return <dl className="shortcuts">{listed.map(row => <div key={row.label}>
    <dt>{row.keys.map(key => <kbd key={key}>{signs[key] ?? key}</kbd>)}</dt><dd>{row.label}</dd>
  </div>)}</dl>
}
