import { useEffect, useState } from 'react'
import type { Location } from '../history'
import { panels } from './registry'

type Panel = typeof panels[number]['id'] | null

export function usePanels(
  location: Location,
  viewer: boolean,
  canSearch: boolean,
  editable: boolean,
  selectMode: boolean,
  clearSelection: () => void,
) {
  const [panel, setPanel] = useState<Panel>(null)
  const [menu, setMenu] = useState<'' | 'tab' | 'settings' | 'actions'>('')
  const [chrome, setChrome] = useState(true)
  const availablePanels = panels.filter(({id}) => {
    if (id === 'search') return canSearch
    if (id === 'tag') return editable
    if (id === 'move') return selectMode && window.__homeGallery?.user?.move
    if (id === 'share') return viewer && !window.__homeGallery?.shareSession
    return true
  })

  useEffect(() => {
    if (selectMode || panel === 'zip' || (panel === 'tag' && !viewer) ||
      !availablePanels.some(item => item.id === panel)) setPanel(null)
    if (selectMode) clearSelection()
    setMenu('')
    setChrome(true)
  }, [location.pathname, location.search])

  function openPanel(next: Panel, keepSelection = false) {
    if (next && !availablePanels.some(item => item.id === next)) return
    const value = next === panel ? null : next
    setPanel(value)
    setMenu('')
    if (value !== 'tag' && !keepSelection) clearSelection()
    setChrome(true)
  }

  function closeSelectionPanels() {
    setPanel(null)
    setMenu('')
  }

  return {panel, setPanel, menu, setMenu, chrome, setChrome, availablePanels, openPanel, closeSelectionPanels}
}
