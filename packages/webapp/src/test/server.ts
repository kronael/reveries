import { setupWorker } from 'msw/browser'
import { http, HttpResponse } from 'msw'
import { imageEntry, searchPage, suggested } from './fixtures'

const PNG = Uint8Array.from(atob(
  'iVBORw0KGgoAAAANSUhEUgAAAB4AAAAUCAIAAAAVyRqTAAAAHUlEQVR4nGNooBlgGDV61OhRo0eNHjV61OihaDQA+o2ELgHZadsAAAAASUVORK5CYII='
), c => c.charCodeAt(0))

export const worker = setupWorker(
  http.get('*/api/search.json', () => HttpResponse.json(searchPage())),
  http.get('*/api/suggest.json', ({request}) => {
    const params = new URL(request.url).searchParams
    const category = params.get('browse')
    if (!category) return HttpResponse.json(suggested)
    const base = {category, scope: '', count: 3, offset: 0, limit: 48, total: 1}
    if (category === 'home') return HttpResponse.json({...base, level: 'home',
      categories: [{key: 'years', title: 'Years', count: 3, query: ''},
        {key: 'albums', title: 'Albums', count: 3, query: ''},
        {key: 'all', title: 'All photos', count: 3, query: ''}]})
    if (!params.has('section')) return HttpResponse.json({...base, level: 'sections',
      sections: [{key: '2024', title: '2024', count: 3, query: 'year:2024'}]})
    return HttpResponse.json({...base, level: 'groups', groups: [{key: 'tag:summer',
      kind: 'tag', title: 'Summer', count: 3, query: 'year:2024 tag:summer',
      covers: [imageEntry()]}]})
  }),
  http.get('*/api/entry/:id', ({params}) => HttpResponse.json(imageEntry({id: String(params.id)}))),
  http.get('*/api/events/stream', () => new HttpResponse('', {headers: {'Content-Type': 'text/event-stream'}})),
  http.get('*/files/*', () => new HttpResponse(PNG, {headers: {'Content-Type': 'image/png'}})),
  http.get('https://*.tile.openstreetmap.org/*', () => new HttpResponse(PNG, {headers: {'Content-Type': 'image/png'}})),
)
