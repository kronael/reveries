import { useEffect, useRef, useState } from 'react'
import { useAppContext } from '../AppContext'
import { photosPath } from '../routes'
import { sourceUrl } from '../single/Details'
import { toAbsoluteUrl } from '../utils/toAbsoluteUrl'
import { Icon } from './Icon'

export function Menu() {
  const {route, disabled, editable, fullEntry, config, panel, openPanel,
    go, startSelection, tagWrites, menu, setMenu, showAnnotations, setShowAnnotations, reduceMotion, setReduceMotion} = useAppContext()
  const user = window.__homeGallery?.user
  const label = route.home ? 'Settings' : 'Actions'
  const ref = useRef<HTMLDivElement>(null)
  const [message, setMessage] = useState('')
  const [error, setError] = useState('')
  const files = fullEntry?.files?.filter(file => config.sources?.some(source =>
    source.downloadable && source.indexName === file.index)) || []
  useEffect(() => { setMessage(''); setError('') }, [route.id])
  useEffect(() => {
    if (!menu) return
    const close = (event: PointerEvent) => {
      if (!ref.current?.contains(event.target as Node)) setMenu(false)
    }
    document.addEventListener('pointerdown', close)
    return () => document.removeEventListener('pointerdown', close)
  }, [menu])
  async function copy() {
    setError('')
    try {
      await navigator.clipboard.writeText(toAbsoluteUrl(`share/${route.id}`))
      setMessage('Link copied. The recipient needs gallery access.')
    } catch (reason) { setError((reason as Error).message) }
  }
  const tagChanges = editable && tagWrites.length > 0 &&
    <button onClick={() => openPanel('tag')}>Tag changes ({tagWrites.length})</button>
  return <div className="menu" ref={ref}>
    <button className="icon" aria-label={label} title={label} aria-expanded={menu}
      onClick={() => setMenu(!menu)}>{route.home && user?.picture
        ? <img className="avatar" src={toAbsoluteUrl(`files/${user.picture}`)} alt="" />
        : <Icon name={route.home ? 'settings' : 'more'} />}</button>
    {menu && <div className="menu-actions" role="group" aria-label="Actions">
      {route.home ? <>{tagChanges}{user && <a href={toAbsoluteUrl('auth/')}>Account</a>}<label><input type="checkbox" checked={!reduceMotion}
        onChange={event => setReduceMotion(!event.target.checked)} /> Animations</label>
        <details open><summary>Debug</summary>
        {!disabled('annotation') && <label><input type="checkbox" checked={showAnnotations}
          onChange={event => setShowAnnotations(event.target.checked)} /> Show annotations</label>}
      </details></> : route.viewer ? <>
        {editable && <button onClick={() => openPanel(panel === 'tag' ? null : 'tag')}>Edit tags</button>}
        {!disabled('detail') && <button onClick={() => openPanel(panel === 'info' ? null : 'info')}>Show details</button>}
        {!route.shared && !disabled('similar') && <button
          onClick={() => { openPanel(null); go(`/similar/${route.id}`) }}>Find similar photos</button>}
        {files.length === 1 && <a href={sourceUrl(files[0].index, files[0].filename)} download>Download original</a>}
        {files.length > 1 && <details><summary>Download original</summary>{files.map(file =>
          <a key={file.filename} href={sourceUrl(file.index, file.filename)} download>{file.filename}</a>)}</details>}
        <button onClick={() => void copy()}>Copy link</button>
        {user && !route.shared && <a href={toAbsoluteUrl(`auth/?${new URLSearchParams({picture: route.id})}`)}>
          Use as my picture</a>}
        {message && <p role="status">{message}</p>}
        {error && <p role="alert">{error}</p>}
      </> : <>
        {tagChanges}
        {editable && route.name !== 'map' && !route.category && <button onClick={startSelection}>Select photos</button>}
        {!disabled('map') && <button onClick={() => {
          openPanel(null)
          go(route.name === 'map' ? photosPath(route.query) : `/map?${new URLSearchParams({q: route.query})}`)
        }}>{route.name === 'map' ? 'View photos' : 'Open map'}</button>}
      </>}
    </div>}
  </div>
}
