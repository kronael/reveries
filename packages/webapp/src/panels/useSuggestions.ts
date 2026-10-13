import { useEffect, useState } from 'react'
import { suggestions } from '../api/api'
import type { Suggestions } from '../api/models'
import { useAppContext } from '../AppContext'

export function useSuggestions(text: string, limit = 12) {
  const {route, refresh} = useAppContext()
  const query = route.shared ? `id:${route.id}` : ''
  const [data, setData] = useState<Suggestions | null>(null)
  const [error, setError] = useState('')
  useEffect(() => {
    const controller = new AbortController()
    setData(null)
    setError('')
    suggestions(text, query, limit, controller.signal).then(setData).catch(reason => {
      if (reason.name !== 'AbortError') setError(reason.message)
    })
    return () => controller.abort()
  }, [text, query, refresh, limit])
  return {data, error}
}
