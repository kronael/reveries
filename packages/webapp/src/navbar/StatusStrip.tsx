import { useAppContext } from '../AppContext'
import { getHigherPreviewUrl } from '../utils/preview'
import { queryLabel } from '../utils/format'

export function StatusStrip() {
  const {route, submit, fullEntry, entryError} = useAppContext()
  const cover = route.seed && fullEntry ? getHigherPreviewUrl(fullEntry.previews, 44) : ''
  if (!route.query) return null
  let label = queryLabel(route.query)
  if (route.name === 'years') label = `Year ${route.context.split(':')[1]}${route.text ? ` · ${route.text}` : ''}`
  if (route.name === 'similar') label = `Similar to ${route.seed}${route.text ? ` · ${route.text}` : ''}`
  if (route.name === 'faces') label = `Faces like ${route.seed}${route.text ? ` · ${route.text}` : ''}`
  if (route.query === 'type:video') label = 'Videos'
  return <div className={`status-strip ${route.context ? 'has-context' : ''}`}>
    {entryError && route.seed && <span role="alert">{entryError}</span>}
    {route.query && <div className="filter-chip">
      {cover && <img src={cover} alt="Search reference" />}<span title={route.query}>{label}</span>
      <button aria-label="Clear search" onClick={() => submit('')}>×</button>
    </div>}
  </div>
}
