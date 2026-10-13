import { useAppContext } from '../AppContext'
import { formatDate, humanizeBytes, humanizeDuration } from '../utils/format'
import { toAbsoluteUrl } from '../utils/toAbsoluteUrl'
import { faceLabel } from './face-label'
import { viewerPath } from '../routes'
import { useNavigate } from 'react-router-dom'

export function sourceUrl(index: string, filename: string) {
  const path = filename.replaceAll('\\', '/').split('/').map(encodeURIComponent).join('/')
  return toAbsoluteUrl(`api/sources/${encodeURIComponent(index)}/${path}`)
}

export function Details() {
  const {fullEntry: entry, entryError, config, disabled, submit, route,
    showAnnotations, setShowAnnotations, openPanel} = useAppContext()
  const navigate = useNavigate()
  if (entryError) return <p role="alert">{entryError}</p>
  if (!entry) return <p role="status">Loading details…</p>
  const hasGeo = Number.isFinite(entry.latitude) && Number.isFinite(entry.longitude)
  const [year, month, day] = entry.date.slice(0, 10).split('-')
  const date = `${formatDate(config.format?.date || '%d.%m.%Y', entry.date)} ${formatDate(config.format?.time || '%H:%M:%S', entry.date)}`
  const place = [entry.road, entry.city, entry.country].filter(Boolean).join(', ')
  const camera = [entry.make, entry.model].filter(value => value && !/^unknown$/i.test(value))
  const exposure = [entry.iso && entry.iso > 0 ? `ISO ${entry.iso}` : '',
    entry.aperture && entry.aperture > 0 ? `Aperture ${entry.aperture}` : '',
    entry.ShutterSpeedRaw && !/^unknown$/i.test(entry.ShutterSpeedRaw) ? `Shutter ${entry.ShutterSpeedRaw}` : '',
    entry.focalLength && entry.focalLength > 0 ? `Focal length ${entry.focalLength}` : ''].filter(Boolean)
  return <div className="details">
    {!disabled('date') && !route.shared
      ? <button onClick={() => submit(`year:${year} month:${month} day:${day}`)}>{date}</button>
      : <p>{date}</p>}
    {!disabled('nav') && !route.shared && route.query && <button onClick={() => {
      openPanel(null)
      navigate(viewerPath(entry.id, ''), {state: {returnTo: '/'}})
    }}>Show in all photos</button>}
    {place && <p>{place}</p>}
    {!disabled('map') && !route.shared && hasGeo && <button onClick={() => {
      openPanel(null)
      navigate(`/map?${new URLSearchParams({lat: String(entry.latitude), lng: String(entry.longitude),
        zoom: '14', q: route.query})}`)
    }}>Show on map ({entry.latitude!.toFixed(4)}, {entry.longitude!.toFixed(4)})</button>}
    {entry.description && <p>{entry.description}</p>}
    {!!entry.files?.length && <section><h3>Files</h3>{entry.files.map(file =>
      <p key={`${file.index}:${file.filename}`}>{file.filename} · {humanizeBytes(file.size)}</p>)}</section>}
    <p>{entry.width} × {entry.height}</p>
    {entry.type === 'video' && <p>Duration {humanizeDuration(entry.seconds ?? entry.duration ?? 0)}</p>}
    {!disabled('tag') && <div className="chips">{entry.tagQueries?.map(tag =>
      tag.query && !route.shared ? <button key={tag.name} onClick={() => submit(tag.query!)}>{tag.name}</button>
        : <span key={tag.name}>{tag.name}{tag.error && <span role="alert">{tag.error}</span>}</span>)}</div>}
    {!!camera.length && <p>{camera.join(' ')}</p>}
    {!!exposure.length && <p>{exposure.join(' · ')}</p>}
    {!disabled('annotation') && (!!entry.faces?.length || !!entry.objects?.length) && <section>
      <h3>Faces and objects</h3>
      {!route.shared && <button aria-pressed={showAnnotations} onClick={() => setShowAnnotations(!showAnnotations)}>
        {showAnnotations ? 'Hide' : 'Show'} faces and objects</button>}
      {entry.faces?.map((face, index) => <p key={index}>{faceLabel(face)} {!route.shared && <button
        onClick={() => { openPanel(null); navigate(`/faces/${entry.id}/${index}`) }}>Find similar face {index + 1}</button>}</p>)}
      {entry.objects?.map((object, index) => <p key={index}>{object.class} ({object.score})</p>)}
    </section>}
    <details><summary>Technical details</summary><p>{entry.id} · {entry.type}</p></details>
  </div>
}
