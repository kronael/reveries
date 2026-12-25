import { useEffect, useRef, useState } from 'react'
import { useLocation } from '../history'
import { useAppContext } from '../AppContext'
import { Zoomable } from './Zoomable'
import { MediaViewImage } from './MediaViewImage'
import { MediaViewVideo } from './MediaViewVideo'
import { Tools } from './Tools'
import { Details } from './Details'
import { Icon } from '../navbar/Icon'

export function MediaView() {
  const app = useAppContext()
  const {page, route, loading, error, disabled, fullEntry, entryError, reset, index, move,
    firstVisible, lastViewed, positions, chrome, setChrome, showAnnotations} = app
  const location = useLocation()
  const [zoom, setZoom] = useState(1)
  const [details, setDetails] = useState(false)
  const viewer = useRef<HTMLElement>(null)
  const {menu} = app
  const playing = useRef(false)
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

  const [failed, setFailed] = useState('')
  function dispatch({type}: {type: string}) {
    if (type === 'next' || type === 'prev') void move(page.offset + index + (type === 'next' ? 1 : -1))
    if (type === 'play' || type === 'pause') {
      playing.current = type === 'play'
      setChrome(!playing.current)
    }
  }

  useEffect(() => {
    if (!details) return
    const shrinking = viewer.current!.querySelector('.viewer-media')!.getAnimations()
    void Promise.allSettled(shrinking.map(animation => animation.finished)).then(() => {
      const focused = document.activeElement
      if (focused?.closest('.viewer-details')) focused.scrollIntoView({block: 'nearest'})
    })
  }, [details])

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
    {media && failed === media.id && <p role="alert">Photo couldn't load.
      <button onClick={() => setFailed('')}>Retry</button></p>}
    <div className="viewer-media" onClick={event => {
      if (!app.panel && !menu && !(event.target as HTMLElement).closest('button, a, summary, video')) setChrome(!chrome)
    }}>
      {!media && <p role="status">{loading ? 'Loading photo…' : 'Photo not found.'}</p>}
      {media && failed !== media.id && (media.type === 'video' ? <MediaViewVideo key={media.id} media={media} dispatch={dispatch} /> :
        <Zoomable key={media.id} childWidth={media.width} childHeight={media.height} onZoom={setZoom}
          onSwipe={swipe}>
          <MediaViewImage media={media} onError={() => setFailed(media.id)} prev={page.items[index - 1]} next={page.items[index + 1]}
            zoomFactor={zoom} showAnnotations={showAnnotations && !disabled('annotation')} />
        </Zoomable>)}
      <div className={`viewer-controls ${!chrome ? 'chrome-hidden' : ''}`}>
        {!disabled('nav') && (page.total > 1 || page.story) && <>
          <button className="icon previous" aria-label="Previous photo" title="Previous photo"
            disabled={loading || !!error || index < 0 || page.offset + index <= 0}
            onClick={() => dispatch({type: 'prev'})}><Icon name="back" /></button>
          <button className="icon next" aria-label="Next photo" title="Next photo"
            disabled={loading || !!error || index < 0 || !page.story && page.offset + index >= page.total - 1}
            onClick={() => dispatch({type: 'next'})}><Icon name="next" /></button>
        </>}
        {media && <Tools onDetails={showDetails} />}
      </div>
    </div>
    {media && !disabled('detail') && <section className="viewer-details" aria-label="Details"><Details /></section>}
  </main>
}
