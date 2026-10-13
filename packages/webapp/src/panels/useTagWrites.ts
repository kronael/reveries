import { useState } from 'react'
import { pushEvent } from '../api/api'
import type { TagEvent } from '../api/models'

type TagWrite = {event: TagEvent, error: string, sending: boolean}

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
