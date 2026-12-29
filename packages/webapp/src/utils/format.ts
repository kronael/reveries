import type { Page } from '../api/models'

export const humanizeDuration = (duration: number | string) => {
  const clock = typeof duration === 'string' ? duration.replace(/^(\d+(?:\.\d+)?) s$/, '$1') : ''
  const parts = typeof duration === 'string' ? clock.split(':') : []
  if (parts.length > 3 || parts.some(part => !/^\d+(?:\.\d+)?$/.test(part))) {
    throw new Error(`Invalid media duration: ${duration}`)
  }
  const seconds = typeof duration === 'number'
    ? duration
    : parts.reduce((seconds, part) => seconds * 60 + Number(part), 0)
  if (!Number.isFinite(seconds) || seconds < 0) {
    throw new Error(`Invalid media duration: ${duration}`)
  }
  const rounded = Math.round(seconds)
  const hours = Math.floor(rounded / 3600)
  const min = String(Math.floor((rounded % 3600) / 60))
  const sec = String(rounded % 60)
  if (hours > 0) {
    return `${hours}:${min.padStart(2, '0')}:${sec.padStart(2, '0')}`
  }
  return `${min.padStart(2, '0')}:${sec.padStart(2, '0')}`
}

const isValidDate = (date: string) => !Number.isNaN(Date.parse(date))

export const humanizeBytes = (bytes: number) => {
  const units = ['B', 'KB', 'MB', 'GB', 'TB']
  let unitIndex = 0
  while (bytes > 786 && unitIndex < units.length - 1) {
    unitIndex++
    bytes /= 1024
  }
  return `${bytes.toLocaleString(undefined, {maximumFractionDigits: 1})} ${units[unitIndex]}`
}

const englishPlural = new Intl.PluralRules('en')

export const plural = (count: number, noun: string) =>
  `${count.toLocaleString()} ${englishPlural.select(count) === 'one' ? noun : `${noun}s`}`

/** A list whose every item is a video says videos; photos is the word for any other. */
export function countLabel(page: Page) {
  const videos = page.total > 0 && page.items.length === page.total && page.items.every(item => item.type === 'video')
  return plural(page.total, videos ? 'video' : 'photo')
}

/** What a person wrote about a photo; an old camera writes its own name there. */
export const caption = ({description = ''}: {description?: string}) => / DIGITAL CAMERA$/.test(description) ? '' : description

/** How people read a tag: a trip or a person by its name, a user's own tag with the user. */
export function tagName(tag: string) {
  const own = /^@([^/]+)\/(.+)$/.exec(tag)
  return own ? `${own[2]} · ${own[1]}` : tag.replace(/^(journey\/[^/]+|person)\/(?=.)/i, '')
}

const dayFormat = new Intl.DateTimeFormat('en-GB',
  {day: 'numeric', month: 'long', year: 'numeric'})
const dayTimeFormat = new Intl.DateTimeFormat('en-GB', {weekday: 'short',
  day: 'numeric', month: 'long', year: 'numeric', hour: 'numeric', minute: '2-digit'})
const monthFormat = new Intl.DateTimeFormat('en-GB', {month: 'long', year: 'numeric'})

/** The name of a month written as `2024-06`. */
export function formatMonth(month: string) {
  const day = `${month}-15`
  return isValidDate(day) ? monthFormat.format(new Date(day)) : month
}

export function formatDay(date: string) {
  return isValidDate(date) ? dayFormat.format(new Date(date)) : date
}

export function formatDayTime(date: string) {
  return isValidDate(date) ? dayTimeFormat.format(new Date(date)) : date
}
