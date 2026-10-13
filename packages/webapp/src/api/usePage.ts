import { useCallback, useEffect, useRef, useState } from 'react'
import { search } from './api'
import type { Page } from './models'

const empty: Page = {items: [], offset: 0, total: 0, limit: 200}

export function usePage(query: string, around: string, shared: boolean, limit = 200) {
  const injected = window.__homeGallery
  const injectedPage = injected?.searchQuery === query ? injected.searchPage : undefined
  const initial = injectedPage && limit < 200 ? {...injectedPage, items: injectedPage.items.slice(0, limit), limit} : injectedPage
  const [page, setPage] = useState(initial || empty)
  const [loading, setLoading] = useState(!initial)
  const [error, setError] = useState('')
  const [revision, setRevision] = useState(0)
  const current = useRef(page)
  const sequence = useRef(0)
  const controller = useRef<AbortController | null>(null)
  const pending = useRef<Promise<Page | undefined> | null>(null)
  const initialized = useRef(false)
  const firstVisible = useRef(initial?.offset || 0)

  const load = useCallback((mode: 'reset' | 'more' | 'before', offset: number,
    id = '') => {
    if (mode !== 'reset' && pending.current)
      return pending.current
    controller.current?.abort()
    controller.current = new AbortController()
    const token = ++sequence.current
    setLoading(true)
    setError('')
    const scopedQuery = shared ? `id:${around} ${query}`.trim() : query
    const task = search(scopedQuery, offset, id, controller.current.signal, limit)
      .catch(reason => {
        if (reason.status === 404 && id) {
          return search(scopedQuery, offset, '', controller.current!.signal, limit)
            .then(result => result.total && !result.items.length
              ? search(scopedQuery, Math.max(0, result.total - limit), '',
                controller.current!.signal, limit) : result)
        }
        throw reason
      })
      .then(async result => {
        if (sequence.current !== token)
          return undefined
        const previous = current.current
        const next = mode === 'reset' ? result : {
          ...result,
          offset: mode === 'before' ? result.offset : previous.offset,
          items: mode === 'before'
            ? result.items.slice(0, previous.offset - result.offset).concat(previous.items)
            : previous.items.concat(result.items),
        }
        if (next.items.length > 600) {
          const trim = next.items.length - 600
          const start = mode === 'before' ? next.offset : next.offset + trim
          const focused = document.activeElement?.closest<HTMLElement>('[data-photo]')?.dataset.photo
          const focusIndex = focused ? next.items.findIndex(item => item.id === focused) + next.offset : firstVisible.current
          if (firstVisible.current < start || firstVisible.current >= start + 600 ||
            focusIndex < start || focusIndex >= start + 600) {
            Object.assign(next, previous)
          } else if (mode === 'before') next.items = next.items.slice(0, 600)
          else { next.items = next.items.slice(trim); next.offset += trim }
        }
        current.current = next
        setPage(next)
        setRevision(value => value + 1)
        return next
      }).catch(reason => {
        if (sequence.current === token && reason.name !== 'AbortError')
          setError(reason.message)
        return undefined
      }).finally(() => {
        if (sequence.current === token) {
          pending.current = null
          setLoading(false)
        }
      })
    pending.current = task
    return task
  }, [query, shared, shared ? around : '', limit])

  useEffect(() => {
    if (!initialized.current && initial) {
      initialized.current = true
      return
    }
    initialized.current = true
    current.current = empty
    setPage(empty)
    firstVisible.current = 0
    void load('reset', 0, around)
    return () => {
      sequence.current++
      controller.current?.abort()
      pending.current = null
    }
  }, [query, load])

  useEffect(() => () => controller.current?.abort(), [])

  function reset(offset = 0, id = '') {
    firstVisible.current = offset
    return load('reset', offset, id)
  }

  function more() {
    const next = current.current.offset + current.current.items.length
    if (shared || limit < 200 || next >= current.current.total)
      return Promise.resolve(current.current)
    return load('more', next)
  }

  function before() {
    if (shared || current.current.offset === 0)
      return Promise.resolve(current.current)
    return load('before', Math.max(0, current.current.offset - 200))
  }

  return {page, loading, error, revision, firstVisible, reset, more, before}
}
