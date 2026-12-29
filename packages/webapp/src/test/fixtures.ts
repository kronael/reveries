import type { Entry, Item, Page, Suggestions } from '../api/models'

export const imageEntry = (overrides: Partial<Entry> = {}): Entry => ({
  id: 'image-000000000000000000000000000001', type: 'image',
  date: '2024-06-01T12:00:00.000Z', width: 1200, height: 800,
  latitude: 0, longitude: 0,
  files: [{index: 'Camera roll', filename: 'Trips/Summer image.jpg', size: 2048, type: 'image'}],
  previews: ['image-preview-128.jpg', 'image-preview-1024.jpg'],
  tags: ['summer'], tagQueries: [{name: 'summer', query: 'tag:summer'}], dayQuery: 'year:2024 month:06 day:01', ...overrides,
})

export function item(overrides: Partial<Item> = {}): Item {
  return {id: 'photo-1', type: 'image', date: '2024-06-01T12:00:00.000Z', width: 1200, height: 800, play: 4,
    previews: ['image-preview-128.jpg', 'image-preview-1024.jpg'], tags: ['summer'], ...overrides}
}

export function searchPage(items: Item[] = [item()], offset = 0, total = items.length): Page {
  return {items, offset, total, limit: 200, months: [{month: '2024-06', offset: 0}],
    title: '', nameable: false}
}

export const suggested: Suggestions = {
  tags: [{name: 'summer', query: 'tag:summer', count: 1}],
  directories: [{path: 'Trips/Summer', name: 'Summer', query: 'path:"Trips/Summer"', count: 1}],
  years: [{year: 2024, query: 'year:2024', count: 1}], places: [],
  videos: {query: 'type:video', count: 0}, recent: ['summer'],
}
