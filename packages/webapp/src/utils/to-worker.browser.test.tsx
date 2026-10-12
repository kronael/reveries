import { afterEach, beforeEach, expect, it, vi } from 'vitest'

import { isSupported, toFactoryWorker, toWorker } from './to-worker'

beforeEach(() => {
  window.__homeGallery = {}
})

afterEach(() => {
  vi.unstubAllGlobals()
})

/** Missing browser worker APIs select the native function and factory. */
it.each(['Worker', 'Blob', 'URL'])('uses native calls without %s', async api => {
  const add = (a: number, b: number) => a + b
  const result = (() => {
    vi.stubGlobal(api, undefined)
    try {
      const supported = isSupported()
      if (supported) return {supported}
      const fn = toWorker('add', add)
      const call = toFactoryWorker('add', () => ({add}))
      return {supported, fn, answer: call('add', 2, 3)}
    } finally {
      vi.unstubAllGlobals()
    }
  })()
  expect(result.supported).toBe(false)
  expect(result.fn).toBe(add)
  expect(await result.answer).toBe(5)
})

/** A browser without object URLs selects native execution. */
it('requires object URL creation', () => {
  vi.stubGlobal('URL', {})
  const supported = isSupported()
  vi.unstubAllGlobals()
  expect(supported).toBe(false)
})

/** The configured worker flag disables an otherwise supported browser. */
it('honors the disabled worker flag', () => {
  expect(isSupported()).toBe(true)
  window.__homeGallery = {disabled: ['worker']}
  expect(isSupported()).toBe(false)
})
