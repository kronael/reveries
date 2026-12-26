import { useEffect, useState } from 'react'
import { useAppContext } from '../AppContext'
import { browse } from '../api/api'
import { photoNotFound } from '../api/useFullEntry'
import type { BrowsePage } from '../api/models'

let running = 0
const queue: (() => void)[] = []
function load(category: string, section: string, offset: number,
  around: string, signal: AbortSignal, query: string) {
  return new Promise<BrowsePage>((resolve, reject) => {
    const start = () => {
      if (signal.aborted) { reject(new DOMException('Aborted', 'AbortError')); next(); return }
      running++
      browse(category, section, offset, around, signal, query).then(resolve, reject)
        .finally(() => { running--; next() })
    }
    function next() { if (running < 4) queue.shift()?.() }
    if (running < 4) start()
    else queue.push(start)
  })
}

export function useBrowse(category: string, section = '', offset = 0, enabled = true, around = '') {
  const [result, setResult] = useState<{target: string, data: BrowsePage} | null>(null)
  const [error, setError] = useState('')
  const [retry, setRetry] = useState(0)
  const {refresh, route} = useAppContext()
  const query = category === 'home' ? '' : route.query
  const target = JSON.stringify([category, section, query])
  const data = result?.target === target ? result.data : null
  useEffect(() => {
    if (!enabled) { setResult(null); return }
    const controller = new AbortController()
    setError('')
    load(category, section, offset, around, controller.signal, query)
      .catch(reason => {
        if (reason.status !== 404 || !around) throw reason
        return load(category, section, offset, '', controller.signal, query)
          .then(data => data.total && !(section ? data.groups : data.sections)?.length
            ? load(category, section, Math.max(0, data.total - 48), '', controller.signal, query) : data)
      }).then(data => { if (!controller.signal.aborted) setResult({target, data}) })
      .catch(reason => {
        if (reason.name === 'AbortError') return
        setError(reason.status === 404 && category.startsWith('similar:') ? photoNotFound : reason.message)
      })
    return () => controller.abort()
  }, [category, section, offset, enabled, retry, refresh, around, query])
  return {data, error, retry: () => setRetry(value => value + 1)}
}
