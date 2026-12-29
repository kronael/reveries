import { toAbsoluteUrl } from '../utils/toAbsoluteUrl'
import type { Entry, Page, Suggestions, TagEvent, BrowsePage } from './models'

function errorMessage(status: number, text: string): string {
  try { return JSON.parse(text).error.message } catch {
    return status === 401 ? 'You are signed out. Sign in from another tab, then try again.'
      : 'The gallery does not work right now. Try again in a minute.'
  }
}

function lostConnection(reason: Error): never {
  throw reason.name === 'AbortError' ? reason : new Error('No connection to the gallery. Try again.')
}

export async function request<T>(path: string, options?: RequestInit): Promise<T> {
  const response = await fetch(toAbsoluteUrl(path), options).catch(lostConnection)
  if (!response.ok) {
    if (response.status === 401 || response.status === 403)
      window.dispatchEvent(new Event('gallery-auth-error'))
    throw Object.assign(new Error(errorMessage(response.status, await response.text())), {status: response.status})
  }
  return response.status === 204 ? undefined as T : response.json().catch(lostConnection)
}

export function changePersonMerge(change: {left: string, right: string} | {undo: string}) {
  return request<void>('api/people/merge', {method: 'POST', body: new URLSearchParams(change)})
}

export function followUser(username: string, show: boolean) {
  return request<void>('auth/follow', {method: 'POST',
    body: new URLSearchParams({user: username, show: show ? '1' : ''}),
  })
}

export function search(query: string, offset = 0, around = '', signal?: AbortSignal, limit = 200, slideshow = false) {
  const params = new URLSearchParams({q: query, offset: String(offset), limit: String(limit)})
  if (around)
    params.set('around', around)
  if (slideshow)
    params.set('slideshow', '1')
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
  }).catch(lostConnection)
  if (!response.ok) throw new Error(errorMessage(response.status, await response.text()))
}

export function eventStream(refresh: () => void) {
  const source = new EventSource(toAbsoluteUrl('api/events/stream'))
  let loaded = window.__homeGallery?.generation
  source.onmessage = message => {
    const {type, action, generation} = JSON.parse(message.data)
    const reloaded = action === 'databaseReloaded' || type === 'databaseReloaded'
    if (type === 'userAction' || reloaded && (!generation || generation !== loaded)) refresh()
    loaded = generation || loaded
  }
  return () => source.close()
}

export function browse(category: string, section = '', offset = 0,
  around = '', signal?: AbortSignal, query = '') {
  const params = new URLSearchParams({browse: category})
  if (query) params.set('q', query)
  else if (category === 'years' && !section) params.set('day', new Date().toLocaleDateString('en-CA'))
  if (category !== 'home') { params.set('offset', String(offset)); params.set('limit', '48') }
  if (section) params.set('section', section)
  if (around) params.set('around', around)
  return request<BrowsePage>(`api/suggest.json?${params}`, {signal})
}
