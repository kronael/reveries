import type { App } from './AppContext'
import { viewerPath } from './routes'

type Screen = 'any' | 'home' | 'list' | 'viewer' | 'play'
export type Row = {keys: string[], label: string, screen: Screen, when?: (app: App) => boolean} &
  ({button: string} | {run: (app: App, event: KeyboardEvent) => void})

export const canPlay = (app: App) => !app.selectMode && !app.route.shared && !app.route.category &&
  !['map', 'play', 'plugin-status'].includes(app.route.name) && app.page.total > (app.route.viewer ? 1 : 0)
const nav = (app: App) => !app.disabled('nav') && !app.route.shared
const canMove = (app: App) => nav(app) && app.page.total > 1
const step = (event: KeyboardEvent) => event.ctrlKey ? event.shiftKey ? 100 : 10 : 1

function press(label: string) {
  const button = document.querySelector<HTMLButtonElement>(`button[aria-label="${label}"]`)
  button?.click()
  return !!button
}

function close(app: App) {
  if (app.menu) { app.setMenu(false); document.querySelector<HTMLElement>('.menu > button')?.focus() }
  else if (app.panel) app.openPanel(null, true)
  else app.openPanel(null)
}

function search(app: App) {
  if (app.panel === 'search') document.querySelector<HTMLInputElement>('.search-form input')?.focus()
  else app.searchHome()
}

function leaveViewer(app: App) {
  const viewer = document.querySelector<HTMLElement>('.viewer[data-details]')
  if (viewer) viewer.scrollTo({top: 0})
  else if (nav(app)) app.back()
}

function showMap(app: App) {
  const item = app.page.items[app.index]
  const lat = app.fullEntry?.latitude ?? item?.lat
  const lng = app.fullEntry?.longitude ?? item?.lng
  const params = new URLSearchParams({q: app.route.query})
  if (Number.isFinite(lat) && Number.isFinite(lng)) {
    params.set('lat', String(lat)); params.set('lng', String(lng)); params.set('zoom', '14')
  }
  app.go(`/map?${params}`)
}

export const rows: Row[] = [
  {keys: ['Escape'], label: 'Close', screen: 'any',
    when: app => app.menu || !!app.panel || app.selectMode, run: close},
  {keys: ['?'], label: 'Show or hide shortcuts', screen: 'any', run: app => app.openPanel('help', true)},
  {keys: ['p', 'MediaPlayPause'], label: 'Play slideshow', screen: 'any', when: canPlay, button: 'Play slideshow'},
  {keys: ['/'], label: 'Search', screen: 'home', when: app => app.canSearch && !app.selectMode, run: search},
  {keys: ['ArrowLeft', 'j', 'Backspace'], label: 'Previous photo, 10 with Ctrl, 100 with Ctrl+Shift',
    screen: 'viewer', when: canMove, run: (app, event) => void app.move(app.page.offset + app.index - step(event))},
  {keys: ['ArrowRight', 'k', 'Space'], label: 'Next photo, 10 with Ctrl, 100 with Ctrl+Shift',
    screen: 'viewer', when: canMove, run: (app, event) => void app.move(app.page.offset + app.index + step(event))},
  {keys: ['Home'], label: 'First photo', screen: 'viewer', when: canMove, run: app => void app.move(0)},
  {keys: ['End'], label: 'Last photo', screen: 'viewer', when: canMove, run: app => void app.move(app.page.total - 1)},
  {keys: ['Escape'], label: 'Back to the photo, then back', screen: 'viewer', when: nav, run: leaveViewer},
  {keys: ['Escape'], label: 'Back to the photo', screen: 'viewer', when: app => !nav(app), run: leaveViewer},
  {keys: ['i'], label: 'Details', screen: 'viewer', when: app => !app.disabled('detail'), button: 'Details'},
  {keys: ['s'], label: 'Similar', screen: 'viewer',
    when: app => !app.route.shared && !app.disabled('similar'), button: 'Similar'},
  {keys: ['m'], label: 'Map', screen: 'viewer', when: app => !app.route.shared && !app.disabled('map'), run: showMap},
  {keys: ['c'], label: 'Show in all photos', screen: 'viewer', when: nav,
    run: app => app.go(viewerPath(app.route.id, ''))},
  {keys: ['t'], label: 'Show or hide controls', screen: 'viewer', run: app => app.setChrome(!app.chrome)},
  {keys: ['Space', 'MediaPlayPause'], label: 'Pause or play', screen: 'play',
    run: () => { if (!press('Pause')) press('Play') }},
  {keys: ['ArrowLeft'], label: 'Previous', screen: 'play', button: 'Previous'},
  {keys: ['ArrowRight'], label: 'Next', screen: 'play', button: 'Next'},
  {keys: ['Escape'], label: 'Leave the slideshow', screen: 'play', run: app => app.back()},
]

function screenOf(route: App['route']): Screen {
  return route.name === 'play' ? 'play' : route.viewer ? 'viewer' : route.home ? 'home' : 'list'
}

export function active(row: Row, app: App) {
  return (row.screen === 'any' || row.screen === screenOf(app.route)) && (!row.when || row.when(app))
}

export function handleKey(event: KeyboardEvent, app: App) {
  const key = event.key === ' ' ? 'space' : event.key.toLowerCase()
  const target = event.target as HTMLElement
  if (event.altKey || event.metaKey || event.ctrlKey && !key.startsWith('arrow')) return
  if (target.closest('video')) return
  if (key !== 'escape' && target.closest('input, textarea, select, [contenteditable="true"]')) return
  if (key === 'space' && target.closest('button, a, summary')) return
  const row = rows.find(row => active(row, app) && row.keys.some(name => name.toLowerCase() === key))
  if (!row) return
  event.preventDefault()
  if ('run' in row) row.run(app, event)
  else press(row.button)
}
