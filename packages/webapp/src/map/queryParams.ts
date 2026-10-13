import { useEffect } from 'react'
import { useMap } from 'react-leaflet'
import { useLocation, useNavigate } from 'react-router-dom'

export function initialView(search: string) {
  const params = new URLSearchParams(search)
  function number(key: string, fallback: number, min: number, max: number) {
    const text = params.get(key)
    const value = text?.trim() ? Number(text) : NaN
    return Number.isFinite(value) && value >= min && value <= max ? value : fallback
  }
  return {lat: number('lat', 0, -90, 90), lng: number('lng', 0, -180, 180), zoom: number('zoom', 2, 1, 18)}
}

export function QueryParams() {
  const map = useMap()
  const navigate = useNavigate()
  const location = useLocation()
  useEffect(() => {
    const change = () => {
      const {lat, lng} = map.getCenter()
      const params = new URLSearchParams(location.search)
      params.set('lat', lat.toFixed(4))
      params.set('lng', lng.toFixed(4))
      params.set('zoom', String(map.getZoom()))
      navigate(`/map?${params}`, {replace: true})
    }
    map.on('moveend', change)
    return () => { map.off('moveend', change) }
  }, [map, location.search, navigate])
  return null
}
