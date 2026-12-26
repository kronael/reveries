import { useEffect, useState } from 'react'
import { entry } from './api'
import type { Entry } from './models'

/** One answer for a photo that is unknown, moved away or hidden from this user. */
export const photoNotFound = 'Photo not found.'

export function useFullEntry(id: string, seed: string) {
  const [fullEntry, setFullEntry] = useState<Entry | null>(null)
  const [entryError, setEntryError] = useState('')
  const [refresh, setRefresh] = useState(0)
  const requested = id || seed

  useEffect(() => {
    setFullEntry(current => current && requested && current.id.startsWith(requested) ? current : null)
    setEntryError('')
    if (!requested) return
    const controller = new AbortController()
    entry(requested, controller.signal).then(setFullEntry).catch(error => {
      if (error.name === 'AbortError') return
      if ([401, 403, 404].includes(error.status)) setFullEntry(null)
      setEntryError(error.status === 404 ? photoNotFound : error.message)
    })
    return () => controller.abort()
  }, [id, seed, refresh])

  function retryEntry() {
    setRefresh(value => value + 1)
  }

  return {
    fullEntry: fullEntry?.id.startsWith(requested) ? fullEntry : null,
    entryError, refresh, retryEntry,
  }
}
