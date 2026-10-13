import { useAppContext } from '../AppContext'
import { formatDate, humanizeBytes, humanizeDuration } from '../utils/format'
import { toAbsoluteUrl } from '../utils/toAbsoluteUrl'
import { faceLabel } from './face-label'
import { useNavigate } from 'react-router-dom'

export function sourceUrl(index: string, filename: string) {
  const path = filename.replaceAll('\\', '/').split('/').map(encodeURIComponent).join('/')
  return toAbsoluteUrl(`api/sources/${encodeURIComponent(index)}/${path}`)
}

export function Details() {
  const {fullEntry: entry, entryError, config, disabled, submit, route} = useAppContext()
  const navigate = useNavigate()
  if (entryError) return <p role="alert">{entryError}</p>
  if (!entry) return <p role="status">Loading details…</p>
  const hasGeo = Number.isFinite(entry.latitude) && Number.isFinite(entry.longitude)
  const [year, month, day] = entry.date.slice(0, 10).split('-')
  return <div className="details">
    <p>{entry.id} · {entry.type} · {entry.width} × {entry.height}</p>
    <p>{formatDate(config.format?.date || '%d.%m.%Y', entry.date)} {formatDate(config.format?.time || '%H:%M:%S', entry.date)}</p>
    {!disabled('date') && <div className="chips">
      <button onClick={() => submit(`year:${year}`)}>{year}</button>
      <button onClick={() => submit(`year:${year} month:${month}`)}>{year}-{month}</button>
      <button onClick={() => submit(`year:${year} month:${month} day:${day}`)}>{entry.date.slice(0, 10)}</button>
    </div>}
    {entry.type === 'video' && <p>Duration {humanizeDuration(entry.seconds ?? Number(entry.duration || 0))}</p>}
    <h3>Files</h3>{entry.files?.map(file => <p key={`${file.index}:${file.filename}`}>
      {file.index}: {file.filename} · {humanizeBytes(file.size)}
      {config.sources?.some(source => source.downloadable && source.indexName === file.index) &&
        <a href={sourceUrl(file.index, file.filename)} download>Download {file.filename}</a>}
    </p>)}
    {!disabled('map') && <>
      <p>{[entry.road, entry.city, entry.country].filter(Boolean).join(', ')}</p>
      {hasGeo && <button onClick={() => navigate(`/map?${new URLSearchParams({
        lat: String(entry.latitude), lng: String(entry.longitude), zoom: '14', q: route.query,
      })}`)}>Show on map ({entry.latitude!.toFixed(4)}, {entry.longitude!.toFixed(4)})</button>}
    </>}
    {entry.description && <p>{entry.description}</p>}
    {!disabled('tag') && <div className="chips">{entry.tagQueries?.map(tag =>
      tag.query ? <button key={tag.name} onClick={() => submit(tag.query!)}>{tag.name}</button>
        : <span key={tag.name}>{tag.name}<span role="alert">{tag.error}</span></span>)}</div>}
    {(entry.make || entry.model) && <p>{entry.make} {entry.model}</p>}
    <p>ISO {entry.iso} · Aperture {entry.aperture} · Shutter {entry.ShutterSpeedRaw} · Focal length {entry.focalLength}</p>
    {!disabled('annotation') && <>
      {entry.faces?.map((face, index) => <p key={index}>{faceLabel(face)} <button
        onClick={() => navigate(`/faces/${entry.id}/${index}`)}>Find similar face {index + 1}</button></p>)}
      {entry.objects?.map((object, index) => <p key={index}>{object.class} ({object.score})</p>)}
    </>}
  </div>
}
