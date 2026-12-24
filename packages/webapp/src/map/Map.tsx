import { useEffect, useState } from 'react'
import { useLocation } from '../history'
import { MapContainer, TileLayer, useMap, useMapEvents } from 'react-leaflet'
import { useAppContext } from '../AppContext'
import { request } from '../api/api'
import { photosPath } from '../routes'
import type { Page } from '../api/models'
import { ClusterMarkers } from './ClusterMarker'
import { QueryParams, initialView } from './queryParams'
import type { GeoItem } from './cluster'

function MapPhotos() {
  const map = useMap()
  const {route, refresh, go, openItem} = useAppContext()
  const [bounds, setBounds] = useState(map.getBounds())
  const [page, setPage] = useState<Page | null>(null)
  const [error, setError] = useState('')
  useMapEvents({moveend: () => setBounds(map.getBounds())})
  useEffect(() => {
    const controller = new AbortController()
    const s = Math.max(-90, bounds.getSouth())
    const n = Math.min(90, bounds.getNorth())
    const w = Math.max(-180, bounds.getWest())
    const e = Math.min(180, bounds.getEast())
    const q = `latitude in [${s}:${n}] longitude in [${w}:${e}] ${route.query}`.trim()
    setError('')
    request<Page>(`api/search.json?${new URLSearchParams({q, limit: '1000'})}`, {signal: controller.signal})
      .then(result => { if (!controller.signal.aborted) setPage(result) })
      .catch(reason => { if (!controller.signal.aborted) setError(reason.message) })
    return () => controller.abort()
  }, [bounds, route.query, refresh])
  const entries = page?.items.filter((item): item is GeoItem => Number.isFinite(item.lat) && Number.isFinite(item.lng)) || []
  return <>
    {error ? <div className="map-message" role="alert">{error}
      <button onClick={() => setBounds(map.getBounds())}>Retry</button></div> :
      page && <div className="map-message" role="status">
        {page.total > entries.length
          ? `Showing ${entries.length} of ${page.total} photos. Zoom in to see more.`
          : entries.length ? `${entries.length} photos` : 'No photos have a location.'}
      </div>}
    <ClusterMarkers entries={entries} width={map.getSize().x} dispatch={(action: any) => {
      if (action.type === 'entryClick') openItem(action.entry.id)
      if (action.type === 'clusterClick') {
        const {south, north, west, east} = action.cluster
        go(photosPath(`latitude in [${south}:${north}] longitude in [${west}:${east}] ${route.query}`.trim()))
      }
      if (action.type === 'viewDateRange')
        go(photosPath(`date in ['${action.from.slice(0, 10)}':'${action.to.slice(0, 10)}'] ${route.query}`.trim()))
    }} />
  </>
}

export function Map() {
  const location = useLocation()
  const view = initialView(location.search)
  return <main className="map-view">
    <MapContainer center={[view.lat, view.lng]} zoom={view.zoom} minZoom={1}
      maxBounds={[[-90, -180], [90, 180]]} style={{width: '100%', height: '100%'}}>
      <TileLayer attribution='&copy; OpenStreetMap contributors'
        url="https://{s}.tile.openstreetmap.org/{z}/{x}/{y}.png" noWrap />
      <QueryParams />
      <MapPhotos />
    </MapContainer>
  </main>
}
