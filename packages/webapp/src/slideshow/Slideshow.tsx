import { useEffect, useRef, useState, type CSSProperties } from 'react'
import { useLocation } from 'react-router-dom'
import { useAppContext } from '../AppContext'
import { entry } from '../api/api'
import type { Entry } from '../api/models'
import { Icon } from '../navbar/Icon'
import { NavBar } from '../navbar/NavBar'
import { viewerPath } from '../routes'
import { formatDay } from '../utils/format'
import { getLowerPreviewUrl } from '../utils/preview'
import { cancel, isMotionAllowed } from '../graphics/transition'
import { run } from './effects'

export function Slideshow() {
  const {page, loading, error, firstVisible, more, reset, route, config, back, go, positions, position,
    reduceMotion} = useAppContext()
  const image = useRef<HTMLImageElement>(null)
  const outgoing = useRef<HTMLImageElement>(null)
  const [leaving, setLeaving] = useState<{id: string, src: string, style: CSSProperties} | null>(null)
  const [presented, setPresented] = useState('')
  const location = useLocation()
  const [playing, setPlaying] = useState(!position?.paused)
  const [, setPosition] = useState(0)
  const [fullEntry, setFullEntry] = useState<Entry | null>(null)
  const [entryError, setEntryError] = useState('')
  const index = firstVisible.current
  const item = page.items[index - page.offset]
  const end = page.offset + page.items.length
  const src = item && getLowerPreviewUrl(item.previews, Infinity) || undefined
  const isPresented = !!item && (presented === item.id || !src)

  function settle() {
    cancel()
    outgoing.current?.getAnimations().forEach(animation => animation.cancel())
  }
  function keep() {
    settle()
    const current = image.current
    if (item && current?.complete && current.naturalWidth) setLeaving({id: item.id, src: current.currentSrc, style:
      {left: current.offsetLeft, top: current.offsetTop, width: current.offsetWidth, height: current.offsetHeight}})
  }
  function toggle() {
    if (playing) { settle(); setLeaving(null) }
    setPlaying(!playing)
  }
  function show(next: number) {
    keep()
    firstVisible.current = next
    setPosition(next)
  }
  function next() {
    if (index + 1 < end) show(index + 1)
    else if (index + 1 >= page.total) { keep(); void reset(0) }
  }
  function previous() {
    if (index > page.offset) show(index - 1)
  }
  function open() {
    if (!item) return
    go(viewerPath(item.id, route.query))
    const saved = positions.current.get(location.key)
    if (saved) saved.paused = !playing
  }

  useEffect(() => {
    if (!playing || !item || !isPresented) return
    const timer = setTimeout(next, item.play * 1000)
    return () => clearTimeout(timer)
  }, [playing, item, page, isPresented])
  useEffect(() => {
    if (item && !src) setLeaving(null)
    const following = page.items[index + 1 - page.offset]
    const url = following && getLowerPreviewUrl(following.previews, Infinity)
    if (url) new Image().src = url
  }, [item?.id])
  useEffect(() => {
    const hide = () => { if (document.hidden) { settle(); setLeaving(null) } }
    document.addEventListener('visibilitychange', hide)
    return () => document.removeEventListener('visibilitychange', hide)
  }, [])
  useEffect(() => {
    if (index + 4 >= end) void more()
  }, [index, end])
  useEffect(() => {
    setEntryError('')
    if (!item) return
    const controller = new AbortController()
    entry(item.id, controller.signal).then(setFullEntry).catch(reason => {
      if (reason.name !== 'AbortError') setEntryError(reason.message)
    })
    return () => controller.abort()
  }, [item?.id])
  useEffect(() => {
    const keydown = (event: KeyboardEvent) => {
      const onButton = (event.target as HTMLElement).closest('button, a')
      if (event.key === ' ' && !onButton) toggle()
      else if (event.key === 'ArrowRight') next()
      else if (event.key === 'ArrowLeft') previous()
      else if (event.key === 'Escape') back()
      else return
      event.preventDefault()
    }
    window.addEventListener('keydown', keydown)
    return () => window.removeEventListener('keydown', keydown)
  })

  const label = playing ? 'Pause' : 'Play'
  const shown = fullEntry?.id === item?.id ? fullEntry : null
  const camera = [shown?.make, shown?.model].filter(value => value && !/^unknown$/i.test(value))
  const details = [item && formatDay(item.date, config.format?.date),
    shown?.road, shown?.city, shown?.country, camera.join(' '),
    item && `${(index + 1).toLocaleString()} of ${page.total.toLocaleString()}`].filter(Boolean).join(' · ')
  return <>
    <NavBar>
      <button className="icon" aria-label="Previous" title="Previous" disabled={index <= page.offset} onClick={previous}><Icon name="back" /></button>
      <button className="icon" aria-label={label} title={label} disabled={!item} onClick={toggle}>
        <Icon name={playing ? 'pause' : 'play'} /></button>
      <button className="icon" aria-label="Next" title="Next" disabled={!item} onClick={next}><Icon name="next" /></button>
      <button disabled={!item} onClick={open}>Open</button>
    </NavBar>
    <main className="slideshow" aria-label="Slideshow">
      {error && <p role="alert">{error}</p>}
      {!loading && !error && !page.total && <p role="status">No photos to play</p>}
      {item && <>
        <img ref={image} alt={`Photo ${item.date} ${item.id}`} src={src}
          onError={() => { setPresented(item.id); setLeaving(null) }} onLoad={event => {
            setPresented(item.id)
            const incoming = event.currentTarget
            const from = outgoing.current
            if (!from || !leaving) return
            if (!isMotionAllowed(reduceMotion)) return setLeaving(null)
            const plan = item.transition?.from === leaving.id ? item.transition : undefined
            void run(plan, from, incoming).then(outcome => { if (outcome === 'done') setLeaving(null) })
          }} />
        {leaving && <img ref={outgoing} className="leaving" alt="" src={leaving.src} style={leaving.style} />}
        {shown?.description && <p className="caption">{shown.description}</p>}
        <p className="slide-details">{details}</p>
        {entryError && <p role="alert">{entryError}</p>}
      </>}
    </main>
  </>
}
