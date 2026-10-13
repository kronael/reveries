import { setupWorker } from 'msw/browser'
import { http, HttpResponse } from 'msw'
import { imageEntry, searchPage, suggested } from './fixtures'

const PNG = Uint8Array.from(atob('iVBORw0KGgoAAAANSUhEUgAAAB4AAAAUCAIAAAAVyRqTAAAAHUlEQVR4nGNooBlgGDV61OhRo0eNHjV61OihaDQA+o2ELgHZadsAAAAASUVORK5CYII='), c => c.charCodeAt(0))

export const worker = setupWorker(
  http.get('*/api/search.json', () => HttpResponse.json(searchPage())),
  http.get('*/api/suggest.json', () => HttpResponse.json(suggested)),
  http.get('*/api/entry/:id', ({params}) => HttpResponse.json(imageEntry({id: String(params.id)}))),
  http.get('*/files/*', () => new HttpResponse(PNG, {headers: {'Content-Type': 'image/png'}})),
  http.get('https://*.tile.openstreetmap.org/*', () => new HttpResponse(PNG, {headers: {'Content-Type': 'image/png'}})),
)
