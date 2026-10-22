import type { FormatUtils } from './FormatUtils'

export const humanizeDuration = (duration: number | string) => {
  const parts = typeof duration === 'string' ? duration.split(':') : []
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

const pad2 = (v : number | string) => ('' + v).padStart(2, '0')

const shortMonths = ['Jan', 'Feb', 'Mar', 'Apr', 'May', 'Jun', 'Jul', 'Aug', 'Sep', 'Oct', 'Nov', 'Dec']
const shortWeekDays = ['Sun', 'Mon', 'Tue', 'Wed', 'Thu', 'Fri', 'Sat']
const weekDays = ['Sunday', 'Monday', 'Tuesday', 'Wednesday', 'Thursday', 'Friday', 'Saturday']

const isValidDate = (date: string) => !Number.isNaN(Date.parse(date))

export const formatDate = (format, date) => {
  if (!date) {
    return 'Unkown'
  }
  if (!isValidDate(date)) {
    return date
  }
  const d = new Date(date)
  return format.replace(/%([YymbdHIlPpMSaA])/g, (_, code) => {
    switch (code) {
      case 'Y': return '' + d.getFullYear()
      case 'y': return ('' + d.getFullYear()).substring(2, 4)
      case 'm': return pad2(d.getMonth() + 1)
      case 'b': return shortMonths[d.getMonth()]
      case 'd': return pad2(d.getDate())
      case 'H': return pad2(d.getHours())
      case 'I': return pad2(d.getHours() % 12 || 12)
      case 'l': return '' + (d.getHours() % 12 || 12) 
      case 'P': return d.getHours() >= 12 ? 'pm' : 'am'
      case 'p': return d.getHours() >= 12 ? 'PM' : 'AM'
      case 'M': return pad2(d.getMinutes())
      case 'S': return pad2(d.getSeconds())
      case 'a': return shortWeekDays[d.getDay()]
      case 'A': return weekDays[d.getDay()]
      default: return ''
    }
  })
}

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

const dayFormat = new Intl.DateTimeFormat(undefined,
  {day: 'numeric', month: 'short', year: 'numeric'})
const dayTimeFormat = new Intl.DateTimeFormat(undefined, {weekday: 'short',
  day: 'numeric', month: 'short', year: 'numeric', hour: 'numeric', minute: '2-digit'})

export function formatDay(date: string, format = '') {
  if (format) return formatDate(format, date)
  return isValidDate(date) ? dayFormat.format(new Date(date)) : date
}

export function formatDayTime(date: string, format: FormatUtils = {}) {
  if (format.date || format.time) return `${formatDate(format.date || '%d.%m.%Y', date)} ` +
    formatDate(format.time || '%H:%M:%S', date)
  return isValidDate(date) ? dayTimeFormat.format(new Date(date)) : date
}

const queryTerm = /^\(?(year|path|tag) ?[:=] ?(["']?)([^()]+)\2\)?$/
const termNames: Record<string, string> = {year: 'Year', path: 'Folder', tag: 'Tag'}

export function queryLabel(query: string) {
  const labels = query.split(') (').map(term => {
    const [, key, quote, value] = term.match(queryTerm) || []
    const isOneValue = quote ? !value.includes(quote) : !/\s/.test(value)
    return key && isOneValue ? `${termNames[key]} ${value}` : ''
  })
  return labels.every(Boolean) ? labels.join(' · ') : query
}
