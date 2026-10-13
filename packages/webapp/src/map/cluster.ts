import type { Item } from '../api/models'

export type GeoItem = Item & {lat: number, lng: number}
type Entry = GeoItem

export class Cluster {
  entries: Entry[] = []
  west: number
  east: number
  south: number
  north: number
  distance: number

  constructor(entry: Entry, distance: number) {
    this.distance = distance
    this.entries.push(entry)
    this.west = entry.lng - distance
    this.east = entry.lng + distance
    this.south = entry.lat - distance
    this.north = entry.lat + distance
  }

  addEntry(entry: Entry) {
    this.entries.push(entry)
  }

  get center(): [number, number] {
    const sum = this.entries
      .reduce(([lat, lng], e) => ([lat + e.lat, lng + e.lng]), [0, 0])
    return [sum[0] / this.entries.length, sum[1] / this.entries.length]
  }

  contains(entry: Entry) {
    return this.west <= entry.lng && entry.lng < this.east &&
      this.south <= entry.lat && entry.lat < this.north
  }

  get length() {
    return this.entries.length
  }
}

export const clusterEntries = (entries: Entry[], distance: number) => {
  const clusters: Cluster[] = []
  for (let entry of entries) {
    const cluster = clusters.find(cluster => cluster.contains(entry))
    if (cluster) {
      cluster.addEntry(entry)
    } else {
      clusters.push(new Cluster(entry, distance))
    }
  }

  //console.log(`Found ${clusters.length} clusters from ${entries.length} entries in ${Date.now() - t0}ms`)
  return clusters
}
