import { toAbsoluteUrl } from '../utils/toAbsoluteUrl'
import type { Entry, Page, Suggestions, TagEvent } from './models'

export async function request<T>(path: string, options?: RequestInit): Promise<T> {
  const response = await fetch(toAbsoluteUrl(path), options)
  if (!response.ok) {
    const text = await response.text()
    throw new Error(text || `HTTP ${response.status}`)
  }
  return response.json()
}

export function search(query: string, offset = 0, around = '', signal?: AbortSignal) {
  const params = new URLSearchParams({q: query, offset: String(offset), limit: '200'})
  if (around)
    params.set('around', around)
  return request<Page>(`api/search.json?${params}`, {signal})
}

export function suggestions(text = '', query = '', limit = 12, signal?: AbortSignal) {
  const params = new URLSearchParams({text, q: query, limit: String(limit)})
  return request<Suggestions>(`api/suggest.json?${params}`, {signal})
}

export function entry(id: string, signal?: AbortSignal) {
  return request<Entry>(`api/entry/${encodeURIComponent(id)}`, {signal})
}

export async function pushEvent(event: TagEvent) {
  const response = await fetch(toAbsoluteUrl('api/events'), {
    method: 'POST',
    headers: {'Content-Type': 'application/json'},
    body: JSON.stringify(event),
  })
  if (!response.ok)
    throw new Error(await response.text() || `HTTP ${response.status}`)
}

export function eventStream(refresh: () => void) {
  const source = new EventSource(toAbsoluteUrl('api/events/stream'))
  source.onmessage = message => {
    const event = JSON.parse(message.data)
    if (event.type === 'userAction' || event.action === 'databaseReloaded' ||
      event.type === 'databaseReloaded')
      refresh()
  }
  return () => source.close()
}
