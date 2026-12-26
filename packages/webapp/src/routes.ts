export function routeOf(pathname: string, search: string) {
  const parts = pathname.split('/').slice(1).map(part => {
    try { return decodeURIComponent(part) } catch { return part }
  })
  const [name, value = '', index = ''] = parts
  const extra = new URLSearchParams(search).get('q') || ''
  const viewer = name === 'view'
  const context = name === 'years' && value ? `year:${value}` : name === 'faces' ? `face:${value}.${index}` : ''
  const query = name === 'search' ? value : [context, extra].filter(Boolean).join(' ')
  const known = ['', 'search', 'photos', 'browse', 'years', 'similar', 'faces',
    'tags', 'view', 'map', 'play', 'plugin-status', 'after']
  return {name, query, viewer,
    category: name === 'browse' ? value : name === 'similar' ? `similar:${value}` :
      name === 'after' ? name : '',
    home: name === '' || name === 'search',
    id: viewer ? value : '', valid: known.includes(name) && (name !== 'browse' ||
      ['years', 'people', 'stories', 'trips', 'albums', 'users', 'places'].includes(value))}
}

const groupCategories: [RegExp, string][] = [
  [/\bpath:"?Trash\b/, '/'], [/\b(face|person|object):|\btag:"?person\//i, '/browse/people'],
  [/\bstory:/, '/browse/stories'], [/\btag:"?journey\//i, '/browse/trips'],
  [/\bcity:/, '/browse/places'], [/\b(tag|path):/, '/browse/albums']]

/** Where Back leads from a group that was opened by its link. */
export const groupHome = (query: string) => groupCategories.find(([term]) => term.test(query))?.[1] ?? '/'
export const isPersonQuery = (query: string) => /\b(face|person):|\btag:"?person\//i.test(query)
export const photosPath = (query: string) => `/photos?${new URLSearchParams({q: query})}`
export const playPath = (query: string) => `/play?${new URLSearchParams({q: query})}`
export const afterPath = (query: string) => `/after?${new URLSearchParams({q: query})}`
export const searchPath = (query: string) => query ? `/search/${encodeURIComponent(query)}` : '/'
export const viewerPath = (id: string, query: string) =>
  `/view/${encodeURIComponent(id)}${query ? `?${new URLSearchParams({q: query})}` : ''}`
