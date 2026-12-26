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

/** Only a complete page of one kind says photos or videos; anything else says items. */
export function countLabel(page: Page) {
  const complete = page.items.length === page.total
  const kind = (type: string) => complete && page.items.every(item => item.type === type)
  return plural(page.total, !page.total || kind('image') ? 'photo' : kind('video') ? 'video' : 'item')
}

/** How people read a tag. Two of `tags` that would read the same keep their stored text. */
export function tagNames(tags: string[] = []) {
  const short = (tag: string) => tag.replace(/^(@[^/]+\/|person\/|journey\/[^/]+\/)/i, '') || tag
  const first = new Map<string, string>(), shared = new Set<string>()
  for (const tag of tags) {
    if (!first.has(short(tag))) first.set(short(tag), tag)
    else if (first.get(short(tag)) !== tag) shared.add(short(tag))
  }
  return (tag: string) => shared.has(short(tag)) ? tag : short(tag)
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
