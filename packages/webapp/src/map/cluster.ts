import type { Item } from '../api/models'

export type GeoItem = Item & {lat: number, lng: number}

export interface Cluster {
  entries: GeoItem[]
  center: [number, number]
  west: number
  east: number
  south: number
  north: number
}

const mean = (numbers: number[]) => numbers.reduce((total, number) => total + number, 0) / numbers.length

export function clusterEntries(entries: GeoItem[], distance: number): Cluster[] {
  const boxes: Omit<Cluster, 'center'>[] = []
  for (const entry of entries) {
    const box = boxes.find(box => box.west <= entry.lng && entry.lng < box.east &&
      box.south <= entry.lat && entry.lat < box.north)
    if (box) box.entries.push(entry)
    else boxes.push({entries: [entry], west: entry.lng - distance, east: entry.lng + distance,
      south: entry.lat - distance, north: entry.lat + distance})
  }
  return boxes.map(box => ({...box,
    center: [mean(box.entries.map(entry => entry.lat)), mean(box.entries.map(entry => entry.lng))]}))
}
