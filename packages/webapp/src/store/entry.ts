import type { TDatabaseEntry } from '@home-gallery/types/browser'

export type Entry = TDatabaseEntry & {
  id: string
  hash: string
  shortId: string
  type: string
  date: string
  year: number
  width: number
  height: number
  latitude: number
  longitude: number
  tags: string[]
  duration: number | string
  previews: string[]
  files: NonNullable<TDatabaseEntry['files']>
  appliedEventIds?: string[],
  textCache?: string | false
  similarityHash?: string
  semanticEmbedding?: {
    schema: number
    model: string
    version: string
    dimensions: number
    encoding: 'float32'
    data: number[]
  }
  faces?: NonNullable<TDatabaseEntry['faces']>,
}
