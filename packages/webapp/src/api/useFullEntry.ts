import { useEffect, useState } from 'react'
import { entry } from './api'
import type { Entry } from './models'

/** One answer for a photo that is unknown, moved away or hidden from this user. */
export const photoNotFound = 'Photo not found.'

export function useFullEntry(id: string) {
  const [fullEntry, setFullEntry] = useState<Entry | null>(null)
  const [entryError, setEntryError] = useState('')
  const [refresh, setRefresh] = useState(0)

  useEffect(() => {
    setFullEntry(current => current && id && current.id.startsWith(id) ? current : null)
    setEntryError('')
    if (!id) return
    const controller = new AbortController()
    entry(id, controller.signal).then(setFullEntry).catch(error => {
      if (error.name === 'AbortError') return
      if ([401, 403, 404].includes(error.status)) setFullEntry(null)
      setEntryError(error.status === 404 ? photoNotFound : error.message)
    })
    return () => controller.abort()
  }, [id, refresh])

  function retryEntry() {
    setRefresh(value => value + 1)
  }

  function setShare(id: string, share: Entry['share']) {
    setFullEntry(current => current?.id === id ? {...current, share} : current)
  }

  return {
    setShare, fullEntry: fullEntry?.id.startsWith(id) ? fullEntry : null,
    entryError, refresh, retryEntry,
  }
}
