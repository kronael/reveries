import { useMemo } from 'react'
import { Marker, Popup, useMap } from 'react-leaflet'
import * as L from 'leaflet'
import { clusterEntries, type Cluster, type GeoItem } from './cluster'
import { EntryMarker } from './EntryMarker'
import { getHigherPreviewUrl } from '../utils/preview'
import { formatDay, formatDayTime } from '../utils/format'

interface Actions {
  onOpen: (id: string) => void
  onFilter: (filter: string) => void
}

const year = 365 * 24 * 3600 * 1000

function ClusterMarker({cluster, onOpen, onFilter}: Actions & {cluster: Cluster}) {
  const {entries, west, east, south, north} = cluster
  const icon = useMemo(() => L.divIcon({iconSize: [1, 1],
    html: `<div class="cluster-pill">${entries.length}</div>`}), [entries.length])
  const dates = entries.map(entry => entry.date).sort()
  const first = dates[0], last = dates.at(-1)!
  const label = Date.parse(last) - Date.parse(first) > year ? (date: string) => date.slice(0, 4) : formatDay
  return <Marker position={cluster.center} icon={icon}>
    <Popup closeButton={false}>
      <div className="map-photos">{entries.slice(0, 16).map(entry =>
        <button key={entry.id} onClick={() => onOpen(entry.id)}>
          <img className="object-cover" src={getHigherPreviewUrl(entry.previews, 48) || undefined}
            alt={`Photo from ${formatDayTime(entry.date)}`} /></button>)}</div>
      {entries.length > 16 && <p><button onClick={() =>
        onFilter(`latitude in [${south}:${north}] longitude in [${west}:${east}]`)}>
        Show {entries.length - 16} more</button></p>}
      <p><button className="link" onClick={() => onFilter(`date in ['${first.slice(0, 10)}':'${last.slice(0, 10)}']`)}>
        {label(first) === label(last) ? `Show all from ${label(first)}` : `Show all from ${label(first)} to ${label(last)}`}
      </button></p>
    </Popup>
  </Marker>
}

/** The photos of the shown part of the map; five or more close together are one marker. */
export function ClusterMarkers({entries, onOpen, onFilter}: Actions & {entries: GeoItem[]}) {
  const map = useMap()
  const bounds = map.getBounds()
  const clusters = clusterEntries(entries, 32 * (bounds.getEast() - bounds.getWest()) / map.getSize().x)
  return <>
    {clusters.filter(cluster => cluster.entries.length >= 5).map(cluster =>
      <ClusterMarker key={cluster.center.join()} cluster={cluster} onOpen={onOpen} onFilter={onFilter} />)}
    {clusters.filter(cluster => cluster.entries.length < 5).flatMap(cluster => cluster.entries).map(entry =>
      <EntryMarker key={entry.id} entry={entry} onOpen={onOpen} />)}
  </>
}
