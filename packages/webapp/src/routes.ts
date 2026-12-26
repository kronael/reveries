export function routeOf(pathname: string, search: string) {
  const parts = pathname.split('/').slice(1).map(part => {
    try { return decodeURIComponent(part) } catch { return part }
  })
  const [name, value = '', index = ''] = parts
  const extra = new URLSearchParams(search).get('q') || ''
  const viewer = name === 'view'
  const context = name === 'years' && value ? `year:${value}` :
    name === 'faces' ? `face:${value}.${index}` : ''
  const query = name === 'search' ? value : [context, extra].filter(Boolean).join(' ')
  const known = ['', 'search', 'photos', 'browse', 'years', 'similar', 'faces',
    'tags', 'view', 'map', 'play', 'plugin-status', 'after']
  return {name, query, context, text: context ? extra : query, viewer,
    category: name === 'browse' ? value : name === 'similar' ? `similar:${value}` :
      name === 'after' ? name : '',
    home: name === '' || name === 'search',
    seed: name === 'faces' ? value : '',
    id: viewer ? value : '', valid: known.includes(name) && (name !== 'browse' ||
      ['years', 'people', 'stories', 'trips', 'albums', 'users', 'places'].includes(value))}
}

export const isTrashQuery = (query: string) => /^\(?path:"Trash"\)?( order by .*)?$/.test(query)
export const photosPath = (query: string) => `/photos?${new URLSearchParams({q: query})}`
export const playPath = (query: string) => `/play?${new URLSearchParams({q: query})}`
export const afterPath = (query: string) => `/after?${new URLSearchParams({q: query})}`
export const searchPath = (query: string) => query ? `/search/${encodeURIComponent(query)}` : '/'
export const viewerPath = (id: string, query: string) =>
  `/view/${encodeURIComponent(id)}${query ? `?${new URLSearchParams({q: query})}` : ''}`
