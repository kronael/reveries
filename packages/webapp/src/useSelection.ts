import { useEffect, useRef, useState } from 'react'
import type { Page } from './api/models'

export function useSelection(
  items: Page['items'],
  loading: boolean,
  canSelect: boolean,
  closeSelectionPanels: () => void,
  closeMovePanel: () => void,
) {
  const [selected, setSelected] = useState(new Set<string>())
  const [selectMode, setSelectMode] = useState(false)
  const [moved, setMoved] = useState('')
  const anchor = useRef('')

  useEffect(() => {
    if (loading) return
    const available = new Set(items.map(item => item.id))
    setSelected(previous => {
      const next = new Set([...previous].filter(id => available.has(id)))
      return next.size === previous.size ? previous : next
    })
  }, [items, loading])

  function clearSelection() {
    setSelected(new Set())
    setSelectMode(false)
    anchor.current = ''
  }

  function startSelection() {
    if (!canSelect) return
    closeSelectionPanels()
    setSelectMode(true)
    setMoved('')
  }

  function toggle(id: string, range = false) {
    if (!selectMode) startSelection()
    setSelected(previous => {
      const next = new Set(previous)
      const start = items.findIndex(item => item.id === anchor.current)
      const end = items.findIndex(item => item.id === id)
      const ids = range && start >= 0 && end >= 0
        ? items.slice(Math.min(start, end), Math.max(start, end) + 1).map(item => item.id)
        : [id]
      for (const value of ids) {
        if (previous.has(id)) next.delete(value)
        else next.add(value)
      }
      return next
    })
    anchor.current = id
  }

  function finishMove(message: string) {
    setMoved(message)
    setSelected(new Set())
    closeMovePanel()
  }

  return {selected, setSelected, selectMode, startSelection, clearSelection, toggle, moved, finishMove}
}
