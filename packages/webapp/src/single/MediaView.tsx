import { useEffect, useRef, useState } from 'react'
import { navigate, useLocation } from '../history'
import { useAppContext } from '../AppContext'
import { viewerPath } from '../routes'
import { Zoomable } from './Zoomable'
import { MediaViewImage } from './MediaViewImage'
import { MediaViewVideo } from './MediaViewVideo'
import { Tools } from './Tools'
import { Details } from './Details'
import { Icon } from '../navbar/Icon'

export function MediaView() {
  const app = useAppContext()
  const {page, route, loading, error, disabled, fullEntry, entryError, reset, more, before,
    firstVisible, lastViewed, positions, chrome, setChrome, showAnnotations} = app
  const location = useLocation()
  const [zoom, setZoom] = useState(1)
  const [details, setDetails] = useState(false)
  const viewer = useRef<HTMLElement>(null)
  const {menu} = app
  const playing = useRef(false)
  const index = page.items.findIndex(item => item.id.startsWith(route.id))
  const item = page.items[index]
  const media = fullEntry || item

  useEffect(() => {
    playing.current = false
    if (index < 0) void reset(0, route.id)
    setZoom(1)
  }, [route.id])
  useEffect(() => {
    if (item) {
      firstVisible.current = page.offset + index
      const origin = positions.current.get(location.state?.previous ?? '')
      if (origin && lastViewed.current !== item.id)
        Object.assign(origin, {photo: item.id, focus: item.id, offset: firstVisible.current, photoDelta: 0})
      lastViewed.current = item.id
    }
  }, [item, index, page.offset])

  async function move(position: number) {
    if (disabled('nav') || route.shared || !page.total || loading || error || index < 0) return
    const target = Math.max(0, Math.min(page.total - 1, position))
    let next = page
    if (target >= page.offset + page.items.length)
      next = (target === page.offset + page.items.length
        ? await more() : await reset(Math.floor(target / 200) * 200)) || page
    else if (target < page.offset)
      next = (target === page.offset - 1 ? await before() : await reset(Math.floor(target / 200) * 200)) || page
    const result = next.items[target - next.offset]
    if (result) navigate(viewerPath(result.id, route.query), {replace: true, state: location.state})
  }

  function showMap() {
    if (disabled('map') || route.shared) return
    const lat = fullEntry?.latitude ?? item?.lat
    const lng = fullEntry?.longitude ?? item?.lng
    const params = new URLSearchParams({q: route.query})
    if (Number.isFinite(lat) && Number.isFinite(lng)) {
      params.set('lat', String(lat)); params.set('lng', String(lng)); params.set('zoom', '14')
    }
    app.go(`/map?${params}`)
  }

  function dispatch({type}: {type: string}) {
    if (type === 'next' || type === 'prev') void move(page.offset + index + (type === 'next' ? 1 : -1))
    if (type === 'play' || type === 'pause') {
      playing.current = type === 'play'
      setChrome(!playing.current)
    }
  }

  function showDetails() { viewer.current?.scrollTo({top: 96}) }
  function showPhoto() { viewer.current?.scrollTo({top: 0}) }

  function swipe(direction: 'left' | 'right' | 'up' | 'down') {
    if (direction === 'up') {
      if (!disabled('detail')) showDetails()
    } else if (direction === 'down') {
      if (app.panel) app.openPanel(null)
      else if (details) showPhoto()
      else if (!disabled('nav')) app.back()
    } else dispatch({type: direction === 'left' ? 'next' : 'prev'})
  }

  useEffect(() => {
    const keydown = (event: KeyboardEvent) => {
      if (menu || app.panel && event.key === 'Escape') return
      const target = event.target as HTMLElement
      if (target.closest('input, textarea, select, video, [contenteditable="true"]')) return
      if (event.key === ' ' && target.closest('button, a')) return
      const key = event.key.toLowerCase()
      const step = event.ctrlKey ? event.shiftKey ? 100 : 10 : 1
      if (key === 'escape' && details) showPhoto()
      else if (!disabled('nav') && !route.shared) {
        if (['arrowleft', 'j', 'backspace'].includes(key)) void move(page.offset + index - step)
        else if (['arrowright', 'k', ' '].includes(key)) void move(page.offset + index + step)
        else if (key === 'home') void move(0)
        else if (key === 'end') void move(page.total - 1)
        else if (key === 'escape') app.back()
        else if (key === 'c') app.go(viewerPath(route.id, ''))
      }
      if (key === 'i' && !disabled('detail')) showDetails()
      if (key === 's' && !disabled('similar') && !route.shared) app.go(`/similar/${route.id}`)
      if (key === 't') setChrome(!chrome)
      if (key === 'm') showMap()
      if (['arrowleft', 'arrowright', 'j', 'k', ' ', 'backspace', 'home', 'end', 'escape',
        'i', 'a', 's', 't', 'm', 'c'].includes(key)) event.preventDefault()
    }
    window.addEventListener('keydown', keydown)
    return () => window.removeEventListener('keydown', keydown)
  })
  useEffect(() => {
    let timer: ReturnType<typeof setTimeout>
    const wake = () => {
      clearTimeout(timer)
      if (playing.current || app.panel || menu) return
      setChrome(true)
      timer = setTimeout(() => {
        if (!document.activeElement?.matches('input, textarea, select, :focus-visible')) setChrome(false)
      }, 2000)
    }
    const move = (event: PointerEvent) => { if (event.pointerType === 'mouse') wake() }
    if (matchMedia('(pointer: fine)').matches) wake()
    window.addEventListener('pointermove', move)
    return () => { clearTimeout(timer); window.removeEventListener('pointermove', move) }
  }, [route.id, app.panel, menu])

  return <main ref={viewer} className="viewer" data-details={details || undefined}
    data-zoomed={zoom > 1 || undefined} onScroll={event => setDetails(event.currentTarget.scrollTop > 64)}>
    {(error || entryError) && <p role="alert">{error || entryError}
      {entryError && <button onClick={app.retryEntry}>Retry</button>}</p>}
    <div className="viewer-media" onClick={event => {
      if (!app.panel && !menu && !(event.target as HTMLElement).closest('button, a, summary, video')) setChrome(!chrome)
    }}>
      {!media && <p role="status">{loading ? 'Loading photo…' : 'Photo not found.'}</p>}
      {media && (media.type === 'video' ? <MediaViewVideo key={media.id} media={media} dispatch={dispatch} /> :
        <Zoomable key={media.id} childWidth={media.width} childHeight={media.height} onZoom={setZoom}
          onSwipe={swipe}>
          <MediaViewImage media={media} prev={page.items[index - 1]} next={page.items[index + 1]}
            zoomFactor={zoom} showAnnotations={showAnnotations && !disabled('annotation') && !route.shared} />
        </Zoomable>)}
      <div className={`viewer-controls ${!chrome ? 'chrome-hidden' : ''}`}>
        {!disabled('nav') && !route.shared && page.total > 1 && <>
          <button className="icon previous" aria-label="Previous photo" title="Previous photo"
            disabled={loading || !!error || index < 0 || page.offset + index <= 0}
            onClick={() => dispatch({type: 'prev'})}><Icon name="back" /></button>
          <button className="icon next" aria-label="Next photo" title="Next photo"
            disabled={loading || !!error || index < 0 || page.offset + index >= page.total - 1}
            onClick={() => dispatch({type: 'next'})}><Icon name="next" /></button>
        </>}
        {media && <Tools onDetails={showDetails} />}
      </div>
    </div>
    {media && !disabled('detail') && <section className="viewer-details" aria-label="Details"><Details /></section>}
  </main>
}
