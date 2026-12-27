import { useCallback, useEffect, useRef, useState } from 'react'
import { search } from './api'
import type { Page } from './models'

const empty: Page = {items: [], offset: 0, total: 0, limit: 200, title: '', nameable: false}

export function usePage(query: string, around: string, slideshow: boolean) {
  const injected = window.__homeGallery
  const initial = injected?.searchQuery === query && !!injected.searchPage?.slideshow === slideshow
    ? injected.searchPage : undefined
  const [page, setPage] = useState(initial || empty)
  const [pageQuery, setPageQuery] = useState(initial ? query : undefined)
  const [loading, setLoading] = useState(!initial)
  const [error, setError] = useState('')
  const [revision, setRevision] = useState(0)
  const current = useRef(page)
  const sequence = useRef(0)
  const controller = useRef<AbortController | null>(null)
  const pending = useRef<Promise<Page | undefined> | null>(null)
  const initialized = useRef(false)
  const loadedQuery = useRef(query)
  const firstVisible = useRef(initial?.offset || 0)
  // A rename empties the old name's list before the new one is there, so what is shown stays over both.
  const held = useRef(false)
  const heir = useRef('') // the query that takes the shown photos over

  const load = useCallback((mode: 'reset' | 'more' | 'before', offset: number,
    id = '') => {
    if (mode !== 'reset' && pending.current)
      return pending.current
    controller.current?.abort()
    controller.current = new AbortController()
    const token = ++sequence.current
    setLoading(true)
    setError('')
    const task = search(query, offset, id, controller.current.signal, 200, slideshow)
      .then(result => mode === 'reset' && result.total && !result.items.length
        ? search(query, Math.max(0, result.total - 200), '', controller.current!.signal, 200, slideshow)
        : result)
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
        setPageQuery(query)
        heir.current = ''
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
  }, [query, slideshow])

  useEffect(() => {
    if (!initialized.current && initial) {
      initialized.current = true
      return
    }
    initialized.current = true
    const kept = heir.current === query
    const shown = kept || loadedQuery.current === query ?
      current.current.items[firstVisible.current - current.current.offset]?.id || '' : ''
    loadedQuery.current = query
    if (!kept) {
      current.current = empty
      setPage(empty)
      setPageQuery(undefined)
    }
    firstVisible.current = 0
    void load('reset', 0, around || shown).then(next => {
      const index = next && !around ? next.items.findIndex(item => item.id === shown) : -1
      if (next && index >= 0) firstVisible.current = next.offset + index
    })
    return () => {
      sequence.current++
      controller.current?.abort()
      pending.current = null
    }
  }, [query, load])

  useEffect(() => () => controller.current?.abort(), [])

  function reset(offset = 0, id = '') {
    if (held.current) return Promise.resolve(current.current)
    firstVisible.current = offset
    return load('reset', offset, id)
  }

  function more() {
    const next = current.current.offset + current.current.items.length
    if (next >= current.current.total)
      return Promise.resolve(current.current)
    return load('more', next)
  }

  function before() {
    if (current.current.offset === 0)
      return Promise.resolve(current.current)
    return load('before', Math.max(0, current.current.offset - 200))
  }

  /** Keeps the shown list until the returned function is called. */
  function hold() {
    held.current = true
    return () => { held.current = false }
  }
  const handOver = (next: string) => { heir.current = next }

  const isCurrent = pageQuery === query || heir.current === query
  return {page: isCurrent ? page : empty, pageQuery, loading: loading || (!isCurrent && !error),
    error, revision, firstVisible, reset, more, before, hold, handOver}
}
