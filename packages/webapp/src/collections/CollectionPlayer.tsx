import { useEffect, useState } from 'react'
import { Link } from 'react-router-dom'

import { useEntryStore } from '../store/entry-store'
import { toAbsoluteUrl } from '../utils/toAbsoluteUrl'
import type { Collection } from './api'

interface Props {
  collection: Collection
}

export function CollectionPlayer({collection}: Props) {
  const byId = useEntryStore(state => state.id2Entries)
  const entries = collection.entryIds.flatMap(id => byId[id] ? [byId[id]] : [])
  const [position, setPosition] = useState(0)
  const [playing, setPlaying] = useState(false)
  const index = entries.length ? position % entries.length : 0
  const entry = entries[index]
  useEffect(() => {
    if (!playing || entries.length < 2)
      return
    const timer = setInterval(() => setPosition(current => current + 1), 5000)
    return () => clearInterval(timer)
  }, [playing, entries.length])

  if (entries.length === 0)
    return <p role="status">No available media to play</p>

  const video = entry.previews?.find(path => path.includes('video-preview'))
  const preview = entry.previews?.find(path => path.includes('image-preview'))
  const name = entry.files[0]?.filename || entry.shortId
  return (
    <section aria-label="Collection player" className="space-y-4">
      <p role="status">{index + 1} of {entries.length}: {name}</p>
      {video ? <video key={entry.id} controls playsInline aria-label={name}
        src={toAbsoluteUrl(`files/${video}`)} />
        : preview && <img className="max-h-[70vh]" alt={name} src={toAbsoluteUrl(`files/${preview}`)} />}
      <Link to={`/view/${entry.shortId}`}>Open media</Link>
      <button type="button" onClick={() => setPosition(current => (
        (current + entries.length - 1) % entries.length
      ))}>Previous</button>
      <button type="button" onClick={() => setPlaying(current => !current)}>{playing ? 'Pause' : 'Play'}</button>
      <button type="button" onClick={() => setPosition(current => current + 1)}>Next</button>
    </section>
  )
}
