import { useState, useMemo, useEffect } from 'react'
import { useMap, Marker, Popup, useMapEvents } from 'react-leaflet'
import * as L from 'leaflet'

import { clusterEntries } from './cluster'
import { EntryMarker } from './EntryMarker'

import { getHigherPreviewUrl } from '../utils/preview'
import { formatDay } from '../utils/format'
import type { GeoItem as Entry } from './cluster'
import type { Cluster } from './cluster'

const ClusterDate = ({cluster, dispatch}) => {
  const [first, last] = useMemo(() => {
    const dates = cluster.entries.map(entry => entry.date).sort()
    return [dates[0], dates[dates.length - 1]]
  }, [cluster])

  const [fromDate, toDate] = useMemo(() => {
    const diffDays = (new Date(last).getTime() - new Date(first).getTime()) / (24 * 3600 * 1000)

    if (diffDays > 365) {
      return [String(new Date(first).getFullYear()), String(new Date(last).getFullYear())]
    }
    return [formatDay(first), formatDay(last)]
  }, [first, last])

  return <p><button className="link" onClick={() => dispatch({type: 'viewDateRange', from: first, to: last})}>
    {fromDate == toDate ? `View all at ${fromDate}` : `View all from ${fromDate} to ${toDate}`}</button></p>
}

export const ClusterMarker = ({cluster, dispatch}: {cluster: Cluster, dispatch: (action: object) => void}) => {
  const icon = useMemo(() => {
    return L.divIcon({
      iconSize: L.point(1, 1),
      html: `<div class="cluster-pill">${cluster.entries.length}</div>`
    })
  }, [cluster])

  return (
    <Marker position={cluster.center} icon={icon}>
      <Popup closeButton={false}>
        <div className="map-photos">
          {cluster.entries.slice(0, 16).map(entry =>
            <button key={entry.id} onClick={() => dispatch({type: 'entryClick', entry})} className="hover:cursor-pointer" >
              <img className="object-cover" src={getHigherPreviewUrl(entry.previews, 48) || undefined}
                alt={`Photo ${entry.date} ${entry.id}`} />
            </button>)}
        </div>
        {cluster.entries.length > 16 &&
          <p><button className="hover:cursor-pointer" onClick={() => dispatch({type: 'clusterClick', cluster})}>
            and view {cluster.entries.length - 16} more...
          </button></p>
        }
        <ClusterDate cluster={cluster} dispatch={dispatch}/>
      </Popup>
    </Marker>
  )
}

const inBounds = (entry, bounds: L.LatLngBounds) => {
  const {lat, lng} = entry
  return bounds.getWest() <= lng && lng <= bounds.getEast() &&
    bounds.getSouth() <= lat && lat <= bounds.getNorth()
}

const MAX_BOUNDS = L.latLngBounds(L.latLng(-90, -180), L.latLng(90, 180))

export const ClusterMarkers = ({entries, width, dispatch}: {entries: Entry[], width: number, dispatch: (action: object) => void}) => {
  const map = useMap()
  const [bounds, setBounds] = useState(MAX_BOUNDS)

  const update = () => setBounds(map.getBounds())
  useMapEvents({load: update, moveend: update, zoomend: update})
  useEffect(update, [])

  const distance = useMemo(() => {
    const longitudeDiff = bounds.getEast() - bounds.getWest()
    return 32 * longitudeDiff / width
  }, [width, bounds])

  const [viewClusters, viewEntries] = useMemo(() => {
    const entriesInBound = entries.filter(entry => inBounds(entry, bounds))
    const clusters = clusterEntries(entriesInBound, distance)
    return clusters.reduce<[Cluster[], Entry[]]>(([clusters, entries], cluster) => {
      if (cluster.entries.length < 5) {
        entries.push(...cluster.entries)
      } else {
        clusters.push(cluster)
      }
      return [clusters, entries]
    }, [[], []])
  }, [entries, bounds, distance])

  return (
    <>
      {viewClusters.map(cluster =>
        <ClusterMarker key={cluster.center.join(',')} cluster={cluster} dispatch={dispatch} />)}
      {viewEntries.map(entry =>
        <EntryMarker key={`entry-marker-${entry.id}`} entry={entry} dispatch={dispatch}/>)}
    </>
  )
}
