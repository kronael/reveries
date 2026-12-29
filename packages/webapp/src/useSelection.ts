import { useEffect, useRef, useState } from 'react'
import { request } from './api/api'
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
  const [moving, setMoving] = useState(false)
  const [moveError, setMoveError] = useState('')
  const anchor = useRef('')

  useEffect(() => {
    if (loading) return
    const available = new Set(items.map(item => item.id))
    setSelected(previous => {
      const next = new Set([...previous].filter(id => available.has(id)))
      return next.size === previous.size ? previous : next
    })
  }, [items, loading])

  useEffect(() => { setMoveError('') }, [selected])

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
    setMoveError('')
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

  async function moveSelected(target: [string, string], message: string) {
    setMoving(true)
    setMoveError('')
    try {
      await request('api/move', {method: 'POST',
        body: new URLSearchParams([target, ...[...selected].map(id => ['id', id])])})
      setMoved(message)
      setSelected(new Set())
      closeMovePanel()
    } catch (reason) {
      setMoveError((reason as Error).message)
    } finally {
      setMoving(false)
    }
  }

  return {selected, setSelected, selectMode, startSelection, clearSelection, toggle, moved, moving, moveError, setMoveError, moveSelected}
}
