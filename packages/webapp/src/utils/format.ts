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

export const formatDate = (format, date) => {
  if (!date) {
    return 'Unkown'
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

export const humanizeBytes = bytes => {
  const units = ['', 'KB', 'MB', 'GB', 'TB']
  let unitIndex = 0
  while (bytes > 786 && unitIndex < units.length - 1) {
    unitIndex++
    bytes /= 1024
  }
  return `${bytes.toFixed(1)}${units[unitIndex]}`
}
