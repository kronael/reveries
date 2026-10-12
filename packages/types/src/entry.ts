export type TDatabaseEntry = {
  id: string
  hash: string
  type: string
  updated: string
  date?: string
  duration?: number | string
  width?: number
  height?: number
  latitude?: number
  longitude?: number
  lat?: number | string
  lon?: number | string
  road?: string
  city?: string
  country?: string
  description?: string
  make?: string
  model?: string
  iso?: string | number
  aperture?: string | number
  ShutterSpeedRaw?: string | number
  focalLength?: string | number
  tags?: string[]
  previews?: string[]
  files?: {
    id?: string
    index: string
    filename: string
    size: number
    type: string
  }[]
  objects?: {class: string, score: number}[]
  faces?: {gender: string, age?: number, descriptorModel?: string, descriptor?: number[]}[]
  similarityHash?: string
  semanticEmbedding?: {
    schema: number
    model: string
    version: string
    dimensions: number
    encoding: 'float32'
    data: number[]
  }
  plugin: Record<string, unknown>
  [key: string]: unknown
}
