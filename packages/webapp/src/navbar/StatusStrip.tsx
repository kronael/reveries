import { useAppContext } from '../AppContext'
import { getHigherPreviewUrl } from '../utils/preview'

export function StatusStrip() {
  const {route, submit, fullEntry, entryError} = useAppContext()
  const cover = route.seed && fullEntry ? getHigherPreviewUrl(fullEntry.previews, 44) : ''
  if (!route.query) return null
  let label = route.query
  if (route.name === 'years') label = `Year ${route.context.split(':')[1]}${route.text ? ` · ${route.text}` : ''}`
  if (route.name === 'similar') label = `Similar to ${route.seed}${route.text ? ` · ${route.text}` : ''}`
  if (route.name === 'faces') label = `Faces like ${route.seed}${route.text ? ` · ${route.text}` : ''}`
  if (route.query === 'type:video') label = 'Videos'
  if (route.query.startsWith('path:')) label = `Directory ${route.query.slice(5)}`
  return <div className={`status-strip ${route.context ? 'has-context' : ''}`}>
    {entryError && route.seed && <span role="alert">{entryError}</span>}
    {route.query && <div className="filter-chip">
      {cover && <img src={cover} alt="Search reference" />}<span>{label}</span>
      <button aria-label="Clear search" onClick={() => submit('')}>×</button>
    </div>}
  </div>
}
