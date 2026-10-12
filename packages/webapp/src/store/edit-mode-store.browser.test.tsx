import { describe, expect, it } from 'vitest'

import { imageEntry } from '../test/fixtures'
import { useEditModeStore, ViewMode } from './edit-mode-store'
import { useEntryStore } from './entry-store'

describe('edit mode', () => {
  it.fails('RV164: a shift-click range works when the anchor is no longer in the result list', () => {
    const entries = ['e1', 'e2', 'e3'].map(id => imageEntry({id, shortId: id}))
    useEntryStore.getState().setAllEntries(entries)
    useEntryStore.getState().setEntries(entries)
    useEditModeStore.setState({lastSelectedId: 'gone-after-new-search', selectedIds: {}})
    useEditModeStore.getState().toggleRange('e2')
    expect(useEditModeStore.getState().selectedIds).toEqual({e2: true})
  })

  it.fails('RV165: the view mode is not persisted, so the app reopens in browse mode', () => {
    useEditModeStore.getState().setViewMode(ViewMode.EDIT)
    const stored = JSON.parse(localStorage.getItem('gallery-edit-mode') || '{}')
    useEditModeStore.getState().setViewMode(ViewMode.VIEW)
    expect(stored.state).not.toHaveProperty('viewMode')
  })
})
