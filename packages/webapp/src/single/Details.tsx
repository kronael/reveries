import { href } from '../history'
import { useAppContext } from '../AppContext'
import { caption, formatDay, formatDayTime, humanizeBytes, humanizeDuration, tagName } from '../utils/format'
import { toAbsoluteUrl } from '../utils/toAbsoluteUrl'
import { Comments } from './Comments'
import { faceLabel } from './face-label'
import { photosPath, viewerPath } from '../routes'

export function Details() {
  const {fullEntry: entry, entryError, go, route,
    showAnnotations} = useAppContext()
  if (entryError) return <p role="alert">{entryError}</p>
  if (!entry) return <p role="status">Loading details…</p>
  const hasGeo = Number.isFinite(entry.latitude) && Number.isFinite(entry.longitude)
  const date = formatDayTime(entry.date)
  const dayPath = entry.dayQuery ? photosPath(entry.dayQuery) : ''
  const place = [entry.road, entry.city, entry.country].filter(Boolean).join(', ')
  const text = entry.plugin?.inferenceVision?.text?.data
  const exposure = [entry.iso && entry.iso > 0 ? `ISO ${entry.iso}` : '',
    entry.aperture && entry.aperture > 0 ? `Aperture ${entry.aperture}` : '',
    entry.ShutterSpeedRaw && !/^unknown$/i.test(entry.ShutterSpeedRaw) ? `Shutter ${entry.ShutterSpeedRaw}` : '',
    entry.focalLength && entry.focalLength > 0 ? `Focal length ${entry.focalLength}` : ''].filter(Boolean)
  return <div className="details">
    {caption(entry) && <p>{caption(entry)}</p>}
    <Comments key={entry.id} entry={entry} />
    {dayPath
      ? <a href={href(dayPath)} onClick={event => { event.preventDefault(); go(dayPath) }}>{date}</a>
      : <p>{date}</p>}
    {entry.deletedAfter && <p>Will be deleted after {formatDay(`${entry.deletedAfter}T12:00`)}</p>}
    {route.query && !entry.inTrash && <button onClick={() => go(viewerPath(entry.id, ''))}>Show photos around this time</button>}
    {place && <p>{place}</p>}
    {hasGeo && <button onClick={() => go(`/map?${new URLSearchParams({
      lat: String(entry.latitude), lng: String(entry.longitude), zoom: '14', q: route.query,
    })}`)}>Show on map</button>}
    {entry.type === 'video' && <p>Duration {humanizeDuration(entry.seconds ?? entry.duration ?? 0)}</p>}
    <div className="chips">{entry.tagQueries?.map(tag =>
      tag.query ? <button key={tag.name} onClick={() => go(photosPath(tag.query!))}>{tagName(tag.name)}</button>
        : <span key={tag.name}>{tagName(tag.name)}{tag.error && <span role="alert">{tag.error}</span>}</span>)}</div>
    {showAnnotations && (!!entry.faces?.length || !!entry.objects?.length) && <section>
      <h3>Faces and objects</h3>
      {entry.faces?.map((face, index) => <p key={index}>{faceLabel(face)} {!entry.inTrash && <button
        onClick={() => go(photosPath(`face:${entry.id}.${index}`))}>
        {entry.personFaces?.includes(index) ? 'Open this person' : 'Find photos with this face'}</button>}</p>)}
      {entry.objects?.map((object, index) => <p key={index}>{object.class} ({object.score})</p>)}
    </section>}
    {text && <section><h3>Text in the photo</h3><p className="photo-text">{text}</p></section>}
    <details><summary>Technical details</summary>
      <p>{entry.width} × {entry.height} pixels</p>
      {hasGeo && <p>Position {entry.latitude!.toFixed(4)}, {entry.longitude!.toFixed(4)}</p>}
      {!!exposure.length && <p>{exposure.join(' · ')}</p>}
      {!!entry.files?.length && <section><h3>Files</h3>{entry.files.map(file =>
        <p key={`${file.index}:${file.filename}`} title={file.filename}>
          {file.filename.split(/[\\/]/).pop()} · {humanizeBytes(file.size)}</p>)}</section>}
      <p>{entry.type === 'video' ? 'Video' : 'Photo'} ID {entry.id}</p></details>
    {window.__homeGallery?.user && !entry.inTrash && entry.type === 'image' &&
      entry.previews.some(preview => preview.endsWith('image-preview-128.jpg')) &&
      <a href={toAbsoluteUrl(`auth/?${new URLSearchParams({picture: entry.id})}`)}>Use as my picture</a>}
  </div>
}
