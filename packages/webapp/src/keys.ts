import type { App } from './AppContext'
import { viewerPath } from './routes'

type Screen = 'any' | 'top' | 'list' | 'viewer' | 'play'
export type Row = {keys: string[], label: string, screen: Screen, when?: (app: App) => boolean} &
  ({button: string} | {run: (app: App, event: KeyboardEvent) => void})

export const canPlay = (app: App) => !app.selectMode && !app.route.category &&
  !(app.route.search && !app.route.query) &&
  !['map', 'play', 'plugin-status'].includes(app.route.name) && app.page.total > (app.route.viewer ? 1 : 0)
const canMove = (app: App) => app.page.total > 1 || !!app.page.story
const hasRows = (app: App) => !app.menu && !!document.querySelector('.year-sections, .photo-row') &&
  !document.activeElement?.closest('.panel, .inline-search')
const step = (event: KeyboardEvent) => event.ctrlKey ? event.shiftKey ? 100 : 10 : 1

function press(label: string) {
  const button = document.querySelector<HTMLButtonElement>(`button[aria-label^="${label}"]`)
  button?.click()
  return !!button
}

function close(app: App) {
  if (app.menu) { app.setMenu(''); document.querySelector<HTMLElement>('.menu > [aria-expanded="true"]')?.focus() }
  else app.openPanel(null, !!app.panel)
}

function search(app: App) {
  if (app.panel === 'search') document.querySelector<HTMLInputElement>('.search-form input')?.focus()
  else app.searchHome()
}

export function leaveViewer(app: App) {
  const viewer = document.querySelector<HTMLElement>('.viewer[data-details]')
  if (viewer) viewer.scrollTo({top: 0})
  else app.back()
}

function focusCard(card: HTMLElement) {
  card.focus({preventScroll: true})
  card.scrollIntoView({block: 'nearest', inline: 'nearest'})
}

const card = '.group-card:is(a, button:enabled)'
const tile = '.photo-row [data-photo] > button:first-child'
const stop = `.categories button, .people-bar :is(a, button), ${card}, ${tile}`

// A row has no pictures until it is in view; the focus stays where it was while they load.
function enterLine(lines: Element[], index: number, by: number, left: number, from: Element) {
  const line = lines[index]
  if (!line || document.activeElement !== from || !line.isConnected) return
  line.scrollIntoView({block: 'start'})
  if (line instanceof HTMLButtonElement) return line.focus()
  const distance = (card: Element) => Math.abs(card.getBoundingClientRect().left - left)
  const card = line.querySelector<HTMLElement>('[aria-current]') ??
    [...line.querySelectorAll<HTMLElement>(stop)].sort((a, b) => distance(a) - distance(b))[0]
  if (card) focusCard(card)
  else if (line.querySelector('div.group-card')) requestAnimationFrame(() => enterLine(lines, index, by, left, from))
  else enterLine(lines, index + by, by, left, from)
}

function moveRow(line: Element, from: Element, by: number) { // the people grid: same column, next row
  if (!line.matches('.people-grid')) return false
  const cards = [...line.querySelectorAll<HTMLElement>(card)]
  const columns = cards.filter(card => card.offsetTop === cards[0].offsetTop).length
  const next = cards[cards.indexOf(from as HTMLElement) + by * columns]
  if (next) focusCard(next)
  return !!next
}

function moveCard(key: string) {
  const from = document.activeElement!
  const lines = [...document.querySelectorAll(
    '.categories, .year-sections > :is(section, button, .people-bar, .people-grid), .photo-row')]
  const line = lines.findIndex(line => line.contains(from))
  const by = key === 'ArrowUp' || key === 'ArrowLeft' ? -1 : 1
  if (line < 0 || from.matches('section')) {
    const shown = [...document.querySelectorAll<HTMLElement>(`.year-sections ${card}, ${tile}`)].find(card => {
      const box = card.getBoundingClientRect()
      return box.left >= 0 && box.top >= card.closest('.year-sections, .stream-scroll')!.getBoundingClientRect().top
    })
    if (shown) focusCard(shown)
  } else if (key === 'ArrowLeft' || key === 'ArrowRight') {
    const cards = [...lines[line].querySelectorAll<HTMLElement>(stop)]
    const next = cards[cards.indexOf(from as HTMLElement) + by]
    if (next) focusCard(next)
  } else if (!moveRow(lines[line], from, by))
    enterLine(lines, line + by, by, from.getBoundingClientRect().left, from)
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
    when: app => !!app.menu || !!app.panel || app.selectMode, run: close},
  {keys: ['?'], label: 'Show or hide shortcuts', screen: 'any', run: app => app.openPanel('help', true)},
  {keys: ['p', 'MediaPlayPause'], label: 'Play slideshow', screen: 'any', when: canPlay, button: 'Play slideshow'},
  {keys: ['/'], label: 'Search', screen: 'any',
    when: app => !app.selectMode && !app.route.viewer && app.route.name !== 'play', run: search},
  {keys: ['ArrowLeft', 'ArrowRight', 'ArrowUp', 'ArrowDown'], label: 'Move between pictures',
    screen: 'any', when: hasRows, run: (_, event) => moveCard(event.key)},
  {keys: ['Escape'], label: 'Back', screen: 'list', run: app => app.back()},
  {keys: ['ArrowLeft', 'j', 'Backspace'], label: 'Previous photo. Ctrl goes 10 back, Ctrl+Shift 100',
    screen: 'viewer', when: canMove, run: (app, event) => void app.move(app.page.offset + app.index - step(event))},
  {keys: ['ArrowRight', 'k', 'Space'], label: 'Next photo. Ctrl goes 10 on, Ctrl+Shift 100',
    screen: 'viewer', when: canMove, run: (app, event) => void app.move(app.page.offset + app.index + step(event))},
  {keys: ['Home'], label: 'First photo', screen: 'viewer', when: canMove, run: app => void app.move(0)},
  {keys: ['End'], label: 'Last photo', screen: 'viewer', when: canMove, run: app => void app.move(app.page.total - 1)},
  {keys: ['Escape'], label: 'Back to the photo, then back', screen: 'viewer', run: leaveViewer},
  {keys: ['i'], label: 'Details', screen: 'viewer', button: 'Details'},
  {keys: ['s'], label: 'Similar photos', screen: 'viewer', when: app => !app.fullEntry?.inTrash, button: 'Similar'},
  {keys: ['m'], label: 'Show on map', screen: 'viewer', run: showMap},
  {keys: ['c'], label: 'Show photos around this time', screen: 'viewer', when: app => !app.fullEntry?.inTrash,
    run: app => app.go(viewerPath(app.route.id, ''))},
  {keys: ['t'], label: 'Show or hide the buttons', screen: 'viewer', run: app => app.setChrome(!app.chrome)},
  {keys: ['Space', 'MediaPlayPause'], label: 'Pause or play', screen: 'play',
    run: () => { if (!press('Pause')) press('Play') }},
  {keys: ['ArrowLeft'], label: 'Previous photo', screen: 'play', button: 'Previous'},
  {keys: ['ArrowRight'], label: 'Next photo', screen: 'play', button: 'Next'},
  {keys: ['Escape'], label: 'Leave the slideshow', screen: 'play', run: app => app.back()},
]

function screenOf(route: App['route']): Screen {
  return route.name === 'play' ? 'play' : route.viewer ? 'viewer'
    : route.search || route.name === 'photos' && !route.group ? 'top' : 'list'
}

export function active(row: Row, app: App) {
  return (row.screen === 'any' || row.screen === screenOf(app.route)) && (!row.when || row.when(app))
}

export function handleKey(event: KeyboardEvent, app: App) {
  const key = event.key === ' ' ? 'space' : event.key.toLowerCase()
  const target = event.target as HTMLElement
  if (event.altKey || event.metaKey || event.ctrlKey && !key.startsWith('arrow')) return
  if (target.closest('video')) return
  // A browser pages an upright slider against the names of the two keys.
  if ((key === 'pageup' || key === 'pagedown') && target.matches('input[type="range"]')) {
    const slider = target as HTMLInputElement
    event.preventDefault()
    slider[key === 'pagedown' ? 'stepUp' : 'stepDown'](Math.ceil(Number(slider.max) / 10))
    slider.dispatchEvent(new Event('input', {bubbles: true}))
    return
  }
  if (key !== 'escape' && target.closest('input, textarea, select, [contenteditable="true"]')) return
  if (key === 'space' && target.closest('button, a, summary')) return
  const row = rows.find(row => active(row, app) && row.keys.some(name => name.toLowerCase() === key))
  if (!row) return
  event.preventDefault()
  if ('run' in row) row.run(app, event)
  else press(row.button)
}
