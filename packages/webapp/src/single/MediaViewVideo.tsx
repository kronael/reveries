import { useState, useRef } from 'react'
import type { Entry } from '../api/models'
import { getHigherPreviewUrl } from '../utils/preview'
import useBodyDimensions from '../utils/useBodyDimensions'
import { toAbsoluteUrl } from '../utils/toAbsoluteUrl'

interface Props {
  media: Entry
  dispatch: (event: {type: string}) => void
}

export function MediaViewVideo({media, dispatch}: Props) {
  const [playing, setPlaying] = useState(false)
  const [error, setError] = useState('')
  const ref = useRef<HTMLVideoElement>(null)
  const start = useRef<{x: number, y: number} | null>(null)
  const {height, width} = useBodyDimensions()
  const previewSize = Math.max(width, height) * (window.devicePixelRatio || 1)
  const preview = media.previews.find((value: string) => value.includes('video-preview'))
  const url = preview ? toAbsoluteUrl(`files/${preview}`) : ''
  async function play() {
    setError('')
    try { await ref.current!.play() }
    catch (reason) { setError((reason as Error).message) }
  }
  return <div className="video-media">
    <video ref={ref} controls playsInline
      aria-label={media.files?.[0]?.filename || 'Media video'}
      poster={getHigherPreviewUrl(media.previews, previewSize) || undefined}
      onPlay={() => { setPlaying(true); dispatch({type: 'play'}) }}
      onPause={() => { setPlaying(false); dispatch({type: 'pause'}) }}>
      <source src={url} type={`video/${preview?.split('.').at(-1) || 'mp4'}`} />
      Watch video file from <a href={url}>here</a>
    </video>
    {!playing && <div className="video-gesture" onPointerDown={event => {
      event.currentTarget.setPointerCapture(event.pointerId)
      start.current = {x: event.clientX, y: event.clientY}
    }} onPointerCancel={() => { start.current = null }} onPointerUp={event => {
      if (!start.current) return
      const dx = event.clientX - start.current.x
      const dy = event.clientY - start.current.y
      start.current = null
      if (Math.abs(dx) > 40 && Math.abs(dx) > Math.abs(dy) * 1.5)
        dispatch({type: dx < 0 ? 'next' : 'prev'})
      else if (Math.abs(dx) < 10 && Math.abs(dy) < 10) void play()
    }} />}
    {error && <p role="alert">{error} <button onClick={() => void play()}>Retry play</button></p>}
  </div>
}
