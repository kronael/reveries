import { useEffect, useRef, useState } from 'react'
import type { usePage } from '../api/usePage'

const pause = 125 // a drag asks the server at most eight times a second

/** Brings a position of the list into view, loading it when it is not there. */
export function useSeek({page, loading, error, reset}: Pick<ReturnType<typeof usePage>, 'page' | 'loading' | 'error' | 'reset'>) {
  const [target, setTarget] = useState<{at: number, dragging: boolean} | null>(null)
  const [jump, setJump] = useState({id: '', count: 0})
  const asked = useRef({at: -1, time: 0})
  // A refresh may have shortened the list under the thumb.
  const item = target && page.items[Math.min(target.at, page.total - 1) - page.offset]

  useEffect(() => {
    if (!target || !page.total) return
    if (item) {
      setJump(({count}) => ({id: item.id, count: count + 1}))
      if (!target.dragging) setTarget(null)
      return
    }
    const {at, dragging} = target
    if (error || loading && (dragging || asked.current.at === at)) return // a release asks for its own place
    const wait = dragging ? asked.current.time + pause - Date.now() : 0
    const timer = setTimeout(() => {
      asked.current = {at, time: Date.now()}
      void reset(Math.max(0, at - 40)) // some before it, to scroll up into
    }, Math.max(0, wait))
    return () => clearTimeout(timer)
  }, [target, page, loading, error])

  return {jump, seek: (at: number, dragging: boolean) => setTarget({at, dragging}),
    dragging: !!target?.dragging, seeking: !!target, missing: !!target && !item}
}
