import { cleanup } from '@testing-library/react'
import { afterAll, afterEach, beforeAll } from 'vitest'

import { useEditModeStore } from '../store/edit-mode-store'
import { useEntryStore } from '../store/entry-store'
import { useEventStore } from '../store/event-store'
import { useSearchStore } from '../store/search-store'
import { worker } from './server'

beforeAll(async () => {
  await worker.start({
    onUnhandledRequest(request, print) {
      if (request.url.includes('/files/')) return
      print.error()
    },
    quiet: true,
    serviceWorker: {url: '/mockServiceWorker.js'},
  })
})
afterEach(() => {
  cleanup()
  worker.resetHandlers()
  useEntryStore.getState().reset()
  useEventStore.setState({events: [], recentTags: []})
  useSearchStore.setState({query: {type: 'none'}, error: undefined})
  useEditModeStore.setState({selectedIds: {}, showSelected: false})
  localStorage.clear()
  document.querySelector('base[data-test-base]')?.remove()
  window.__homeGallery = {disabled: ['database', 'events', 'serverEvents']}
})

afterAll(async () => {
  worker.stop()
})
