import type { Entry } from '../store/entry'

export const imageEntry = (overrides: Partial<Entry> = {}): Entry => ({
  id: 'image-000000000000000000000000000001',
  shortId: 'image-000000',
  hash: 'image-hash',
  type: 'image',
  updated: '2024-06-01T12:00:00.000Z',
  date: '2024-06-01T12:00:00.000Z',
  year: 2024,
  width: 1200,
  height: 800,
  duration: 0,
  latitude: 0,
  longitude: 0,
  files: [{index: 'Camera roll', filename: 'Trips/Summer image.jpg', size: 2048, type: 'image'}],
  previews: ['image-preview-128.jpg', 'image-preview-1024.jpg'],
  tags: ['summer'],
  plugin: {},
  ...overrides,
})
export const semanticEmbedding = (data: number[]) => ({
  schema: 1,
  model: 'siglip',
  version: 'fixture-v1',
  dimensions: data.length,
  encoding: 'float32' as const,
  data,
})
