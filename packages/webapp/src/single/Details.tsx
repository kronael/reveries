import { href } from '../history'
import { useAppContext } from '../AppContext'
import { formatDayTime, humanizeBytes, humanizeDuration } from '../utils/format'
import { toAbsoluteUrl } from '../utils/toAbsoluteUrl'
import { Comments } from './Comments'
import { faceLabel } from './face-label'
import { photosPath, viewerPath } from '../routes'

export function sourceUrl(index: string, filename: string) {
  const path = filename.replaceAll('\\', '/').split('/').map(encodeURIComponent).join('/')
  return toAbsoluteUrl(`api/sources/${encodeURIComponent(index)}/${path}`)
}

export function Details() {
  const {fullEntry: entry, entryError, config, disabled, go, route,
    showAnnotations} = useAppContext()
  if (entryError) return <p role="alert">{entryError}</p>
  if (!entry) return <p role="status">Loading details…</p>
  const hasGeo = Number.isFinite(entry.latitude) && Number.isFinite(entry.longitude)
  const date = formatDayTime(entry.date, config.format)
  const dayPath = entry.dayQuery ? photosPath(entry.dayQuery) : ''
  const place = [entry.road, entry.city, entry.country].filter(Boolean).join(', ')
  const text = entry.plugin?.inferenceVision?.text?.data
  const exposure = [entry.iso && entry.iso > 0 ? `ISO ${entry.iso}` : '',
    entry.aperture && entry.aperture > 0 ? `Aperture ${entry.aperture}` : '',
    entry.ShutterSpeedRaw && !/^unknown$/i.test(entry.ShutterSpeedRaw) ? `Shutter ${entry.ShutterSpeedRaw}` : '',
    entry.focalLength && entry.focalLength > 0 ? `Focal length ${entry.focalLength}` : ''].filter(Boolean)
  return <div className="details">
    {entry.description && <p>{entry.description}</p>}
    <Comments key={entry.id} entry={entry} />
    {!disabled('date') && dayPath
      ? <a href={href(dayPath)} onClick={event => { event.preventDefault(); go(dayPath) }}>{date}</a>
      : <p>{date}</p>}
    {!disabled('nav') && route.query && <button onClick={() => go(viewerPath(entry.id, ''))}>Show in all photos</button>}
    {place && <p>{place}</p>}
    {!disabled('map') && hasGeo && <button onClick={() => go(`/map?${new URLSearchParams({lat: String(entry.latitude),
      lng: String(entry.longitude), zoom: '14', q: route.query})}`)}>Show on map ({entry.latitude!.toFixed(4)}, {entry.longitude!.toFixed(4)})</button>}
    {entry.type === 'video' && <p>Duration {humanizeDuration(entry.seconds ?? entry.duration ?? 0)}</p>}
    {!disabled('tag') && <div className="chips">{entry.tagQueries?.map(tag =>
      tag.query ? <button key={tag.name} onClick={() => go(photosPath(tag.query!))}>{tag.name}</button>
        : <span key={tag.name}>{tag.name}{tag.error && <span role="alert">{tag.error}</span>}</span>)}</div>}
    {showAnnotations && !disabled('annotation') && (!!entry.faces?.length || !!entry.objects?.length) && <section>
      <h3>Debug annotations</h3>
      {entry.faces?.map((face, index) => <p key={index}>{faceLabel(face)} <button
        onClick={() => go(`/faces/${entry.id}/${index}`)}>Find similar face {index + 1}</button></p>)}
      {entry.objects?.map((object, index) => <p key={index}>{object.class} ({object.score})</p>)}
    </section>}
    {text && <section><h3>Text in the photo</h3><p className="photo-text">{text}</p></section>}
    <details><summary>Technical details</summary>
      <p>{entry.width} × {entry.height}</p>
      {!!exposure.length && <p>{exposure.join(' · ')}</p>}
      {!!entry.files?.length && <section><h3>Files</h3>{entry.files.map(file =>
        <p key={`${file.index}:${file.filename}`} title={file.filename}>
          {file.filename.split(/[\\/]/).pop()} · {humanizeBytes(file.size)}</p>)}</section>}
      <p>{entry.id} · {entry.type}</p></details>
    {window.__homeGallery?.user?.editable && entry.type === 'image' && entry.previews.some(preview => preview.endsWith('image-preview-128.jpg')) &&
      <a href={toAbsoluteUrl(`auth/?${new URLSearchParams({picture: entry.id})}`)}>Use as my picture</a>}
  </div>
}
