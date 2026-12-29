import { useMemo } from 'react'
import { Marker, Popup } from 'react-leaflet'
import * as L from 'leaflet'
import type { GeoItem } from './cluster'
import { getHigherPreviewUrl } from '../utils/preview'
import { formatDayTime } from '../utils/format'

function sizeIn(entry: GeoItem, side: number): [number, number] {
  const scale = side / Math.max(entry.width, entry.height)
  return [entry.width * scale, entry.height * scale]
}

export function EntryMarker({entry, onOpen}: {entry: GeoItem, onOpen: (id: string) => void}) {
  const icon = useMemo(() => L.icon({iconUrl: getHigherPreviewUrl(entry.previews, 64) || '',
    iconSize: sizeIn(entry, 64)}), [entry])
  const [width, height] = sizeIn(entry, 320)
  return <Marker position={[entry.lat, entry.lng]} icon={icon} alt={`Photo from ${formatDayTime(entry.date)}`}>
    <Popup closeButton={false} minWidth={width} maxWidth={width}>
      <img src={getHigherPreviewUrl(entry.previews, 320) || undefined} onClick={() => onOpen(entry.id)}
        alt={`Photo from ${formatDayTime(entry.date)}`} width={width} height={height} />
      <button onClick={() => onOpen(entry.id)}>Open photo</button>
      <p>{formatDayTime(entry.date)}</p>
    </Popup>
  </Marker>
}
