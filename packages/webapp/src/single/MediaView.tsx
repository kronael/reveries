import { useEffect, useRef, useState } from 'react'
import { useLocation, useNavigate } from 'react-router-dom'
import Hammer from 'hammerjs'
import { useAppContext } from '../AppContext'
import { viewerPath } from '../routes'
import { toAbsoluteUrl } from '../utils/toAbsoluteUrl'
import { Zoomable } from './Zoomable'
import { MediaViewImage } from './MediaViewImage'
import { MediaViewVideo } from './MediaViewVideo'
import { sourceUrl } from './Details'

export function MediaView() {
  const app = useAppContext()
  const {page, route, loading, error, disabled, fullEntry, entryError, reset, more, before,
    firstVisible, lastViewed, chrome, setChrome, showAnnotations, setShowAnnotations} = app
  const navigate = useNavigate()
  const location = useLocation()
  const [zoom, setZoom] = useState(1)
  const [menu, setMenu] = useState(false)
  const [actionError, setActionError] = useState('')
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
      lastViewed.current = item.id
      firstVisible.current = page.offset + index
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
    if (disabled('map')) return
    const lat = fullEntry?.latitude ?? item?.lat
    const lng = fullEntry?.longitude ?? item?.lng
    const params = new URLSearchParams({q: route.query})
    if (Number.isFinite(lat) && Number.isFinite(lng)) {
      params.set('lat', String(lat)); params.set('lng', String(lng)); params.set('zoom', '14')
    }
    navigate(`/map?${params}`)
  }

  function dispatch({type}: {type: string}) {
    if (type === 'next' || type === 'prev') void move(page.offset + index + (type === 'next' ? 1 : -1))
    if (type === 'play' || type === 'pause') {
      playing.current = type === 'play'
      setChrome(!playing.current)
    }
  }

  useEffect(() => {
    const keydown = (event: KeyboardEvent) => {
      if (app.panel) return
      const editing = (event.target as HTMLElement)
        .closest('input, textarea, select, button, a, video, [contenteditable="true"]')
      if (editing) return
      const key = event.key.toLowerCase()
      const step = event.ctrlKey ? event.shiftKey ? 100 : 10 : 1
      if (!disabled('nav')) {
        if (['arrowleft', 'j', 'backspace'].includes(key)) void move(page.offset + index - step)
        else if (['arrowright', 'k', ' '].includes(key)) void move(page.offset + index + step)
        else if (key === 'home') void move(0)
        else if (key === 'end') void move(page.total - 1)
        else if (key === 'escape') app.back()
        else if (key === 'c') navigate(viewerPath(route.id, ''), {state: {returnTo: '/'}})
      }
      if (key === 'i' && !disabled('detail')) app.openPanel('info')
      if (key === 'a' && !disabled('annotation')) setShowAnnotations(!showAnnotations)
      if (key === 's' && !disabled('similar')) navigate(`/similar/${route.id}`)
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

  return <main className="viewer">
    {(error || entryError || actionError) && <p role="alert">{error || entryError || actionError}</p>}
    {!media && <p role="status">{loading ? 'Loading photo…' : 'Photo not found.'}</p>}
    {media && <div className="viewer-media" onClick={event => {
      if (!app.panel && !menu && !(event.target as HTMLElement).closest('button, video')) setChrome(!chrome)
    }}>
      {media.type === 'video' ? <MediaViewVideo key={media.id} media={media} dispatch={dispatch} /> :
        <Zoomable key={media.id} childWidth={media.width} childHeight={media.height} onZoom={setZoom}
          onSwipe={event => dispatch({type: event.direction === Hammer.DIRECTION_LEFT ? 'next' : 'prev'})}>
          <MediaViewImage media={media} prev={page.items[index - 1]} next={page.items[index + 1]}
            zoomFactor={zoom} showAnnotations={showAnnotations && !disabled('annotation')} />
        </Zoomable>}
    </div>}
    <div className={`viewer-controls ${!chrome ? 'chrome-hidden' : ''}`}>
      {!disabled('nav') && !route.shared && <>
        <button className="previous" aria-label="Previous photo"
          disabled={loading || !!error || index < 0 || page.offset + index <= 0}
          onClick={() => dispatch({type: 'prev'})}>‹</button>
        <button className="next" aria-label="Next photo"
          disabled={loading || !!error || index < 0 || page.offset + index >= page.total - 1}
          onClick={() => dispatch({type: 'next'})}>›</button>
      </>}
      <button className="more-button" aria-expanded={menu} onClick={() => setMenu(!menu)}>More</button>
      {menu && <div className="more-menu">
        {!disabled('similar') && <button onClick={() => navigate(`/similar/${route.id}`)}>Similar photos</button>}
        {!disabled('annotation') && <button onClick={() => setShowAnnotations(!showAnnotations)}>
          Faces and objects</button>}
        <button onClick={() => navigator.clipboard.writeText(toAbsoluteUrl(`share/${route.id}`))
          .catch(reason => setActionError(reason.message))}>Copy link</button>
        {fullEntry?.files?.filter(file => app.config.sources?.some(source =>
          source.downloadable && source.indexName === file.index))
          .map(file => <a key={file.filename} href={sourceUrl(file.index, file.filename)} download>
            Download original {file.filename}</a>)}
        {!disabled('nav') && <button onClick={() => navigate(viewerPath(route.id, ''), {state: {returnTo: '/'}})}>
          Show in all photos</button>}
        {!disabled('map') && <button onClick={showMap}>Show on map</button>}
      </div>}
    </div>
  </main>
}
