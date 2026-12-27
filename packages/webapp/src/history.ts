import { useEffect, useSyncExternalStore } from 'react'

export interface NavigationState {
  previous?: string
  returnTo?: string
}

export interface Location {
  pathname: string
  search: string
  key: string
  state?: NavigationState
}

const base = new URL(document.baseURI).pathname.replace(/\/$/, '')
const listeners = new Set<() => void>()
const newKey = () => Math.random().toString(36).slice(2, 10)
// A page opened by its address gets a key too: a saved position belongs to one history entry.
if (!window.history.state?.key) window.history.replaceState({key: newKey()}, '')
let current = read()

function read(): Location {
  const {pathname, search} = window.location
  return {pathname: pathname.startsWith(base) ? pathname.slice(base.length) || '/' : pathname,
    search, key: window.history.state?.key ?? 'default', state: window.history.state?.state}
}

function update() {
  current = read()
  listeners.forEach(listener => listener())
}

window.addEventListener('popstate', update)

function subscribe(listener: () => void) {
  listeners.add(listener)
  return () => { listeners.delete(listener) }
}

export function useLocation() {
  return useSyncExternalStore(subscribe, () => current)
}

export function href(path: string) {
  return base + path
}

export function navigate(to: string | -1, {replace = false, state}: {replace?: boolean, state?: NavigationState} = {}) {
  if (to === -1) return window.history.back()
  const entry = {key: newKey(), state}
  if (replace) window.history.replaceState(entry, '', href(to))
  else window.history.pushState(entry, '', href(to))
  update()
}

export function Redirect({to}: {to: string}) {
  useEffect(() => { navigate(to, {replace: true}) }, [to])
  return null
}
