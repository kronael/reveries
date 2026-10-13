import { useEffect, useState } from 'react'
import { suggestions } from '../api/api'
import type { Suggestions } from '../api/models'
import { useAppContext } from '../AppContext'

export function useSuggestions(text: string, limit = 12) {
  const {route, refresh} = useAppContext()
  const [data, setData] = useState<Suggestions | null>(null)
  const [error, setError] = useState('')
  useEffect(() => {
    const controller = new AbortController()
    setData(null)
    setError('')
    suggestions(text, route.query, limit, controller.signal).then(setData).catch(reason => {
      if (reason.name !== 'AbortError') setError(reason.message)
    })
    return () => controller.abort()
  }, [text, route.query, refresh, limit])
  return {data, error}
}
