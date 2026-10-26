import { useState } from 'react'
import { pushEvent } from '../api/api'
import type { TagEvent } from '../api/models'

type TagWrite = {event: TagEvent, error: string, sending: boolean}

export function createUuid() {
  const bytes = crypto.getRandomValues(new Uint8Array(16))
  bytes[6] = bytes[6] & 15 | 64
  bytes[8] = bytes[8] & 63 | 128
  const hex = Array.from(bytes, byte => byte.toString(16).padStart(2, '0')).join('')
  return `${hex.slice(0, 8)}-${hex.slice(8, 12)}-${hex.slice(12, 16)}-${hex.slice(16, 20)}-${hex.slice(20)}`
}

export function useTagWrites() {
  const [tagWrites, setTagWrites] = useState<TagWrite[]>([])
  const [saved, setSaved] = useState<TagEvent | null>(null)
  async function sendTag(event: TagEvent) {
    setSaved(null)
    setTagWrites(previous => [...previous.filter(chip => chip.event.id !== event.id), {event, error: '', sending: true}])
    try {
      await pushEvent(event)
      setSaved(event)
      setTagWrites(previous => previous.filter(chip => chip.event.id !== event.id))
    } catch (reason) {
      setTagWrites(previous => previous.map(chip => chip.event.id === event.id
        ? {...chip, error: (reason as Error).message, sending: false} : chip))
    }
  }
  return {tagWrites, sendTag, saved}
}
