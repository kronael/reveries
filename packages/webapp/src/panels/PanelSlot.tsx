import { useEffect, useRef, useState } from 'react'
import { useAppContext } from '../AppContext'

export function PanelSlot() {
  const {panel, openPanel, availablePanels} = useAppContext()
  const [expanded, setExpanded] = useState(false)
  const start = useRef(0)
  const dragged = useRef(false)
  useEffect(() => setExpanded(false), [panel])
  const item = availablePanels.find(item => item.id === panel)
  if (!item) return null
  const Component = item.component
  return <aside onFocusCapture={event => {
    if ((event.target as HTMLElement).matches('input, textarea, select')) setExpanded(true)
  }} aria-label={`${item.label} panel`} className={`panel ${expanded ? 'expanded' : ''}`}>
    <button className="sheet-handle" aria-label={expanded ? 'Collapse panel' : 'Expand panel'}
      aria-expanded={expanded} onClick={() => { if (!dragged.current) setExpanded(!expanded); dragged.current = false }}
      onPointerDown={event => {
        dragged.current = false
        start.current = event.clientY
        event.currentTarget.setPointerCapture(event.pointerId)
      }}
      onPointerUp={event => {
        const distance = event.clientY - start.current
        if (Math.abs(distance) < 30) return
        dragged.current = true
        if (distance > 0) openPanel(null)
        else setExpanded(true)
      }}><span /></button>
    <div className="panel-heading"><h2>{item.label}</h2>
      <button aria-label={panel === 'tag' ? 'Done' : `Close ${item.label}`} onClick={() => openPanel(null)}
        className={panel === 'tag' ? 'primary' : undefined}>
        {panel === 'tag' ? 'Done' : '×'}</button></div>
    <Component />
  </aside>
}
