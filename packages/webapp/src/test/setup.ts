import { cleanup } from '@testing-library/react'
import { afterAll, afterEach, beforeAll, beforeEach, vi } from 'vitest'
import { worker } from './server'
import '../App.css'

beforeAll(async () => {
  await worker.start({onUnhandledRequest: 'error', quiet: true,
    serviceWorker: {url: '/mockServiceWorker.js'}})
})
beforeEach(() => { window.__homeGallery = {disabled: ['serverEvents']} })
afterEach(() => {
  cleanup()
  worker.resetHandlers()
  vi.restoreAllMocks()
  vi.unstubAllGlobals()
  localStorage.clear()
  document.querySelector('base[data-test-base]')?.remove()
  delete window.__homeGallery
})
afterAll(() => worker.stop())
