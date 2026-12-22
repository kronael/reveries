export function routeOf(pathname: string, search: string) {
  const parts = pathname.split('/').slice(1).map(part => {
    try { return decodeURIComponent(part) } catch { return part }
  })
  const [name, value = '', index = ''] = parts
  const extra = new URLSearchParams(search).get('q') || ''
  const viewer = name === 'view' || name === 'share'
  const context = name === 'years' && value ? `year:${value}` :
    name === 'similar' ? `similar:${value}` :
    name === 'faces' ? `face:${value}.${index}` : ''
  const query = name === 'search' ? value : [context, extra].filter(Boolean).join(' ')
  const known = ['', 'search', 'photos', 'browse', 'years', 'similar', 'faces',
    'tags', 'view', 'share', 'map', 'play', 'plugin-status']
  return {name, query, context, text: context ? extra : query, viewer,
    category: name === 'browse' ? value : '',
    home: name === '' || name === 'search',
    seed: name === 'similar' || name === 'faces' ? value : '',
    id: viewer ? value : '', shared: name === 'share', valid: known.includes(name) && (name !== 'browse' ||
      ['years', 'people', 'trips', 'albums', 'users', 'places'].includes(value))}
}

export const photosPath = (query: string) => `/photos?${new URLSearchParams({q: query})}`
export const playPath = (query: string) => `/play?${new URLSearchParams({q: query})}`
export const searchPath = (query: string) => query ? `/search/${encodeURIComponent(query)}` : '/'
export const viewerPath = (id: string, query: string) =>
  `/view/${encodeURIComponent(id)}${query ? `?${new URLSearchParams({q: query})}` : ''}`
