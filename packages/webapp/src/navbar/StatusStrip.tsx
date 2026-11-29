import { useAppContext } from '../AppContext'
import { getHigherPreviewUrl } from '../utils/preview'

export function StatusStrip() {
  const {route, page, submit, fullEntry, entryError} = useAppContext()
  const cover = route.seed && fullEntry ? getHigherPreviewUrl(fullEntry.previews, 44) : ''
  if (!route.query) return null
  return <div className={`status-strip ${route.context ? 'has-context' : ''}`}>
    {entryError && route.seed && <span role="alert">{entryError}</span>}
    {route.query && <div className="filter-chip">
      {cover && <img src={cover} alt="Search reference" />}<span title={route.query}>{page.title}</span>
      <button aria-label="Clear search" onClick={() => submit('')}>×</button>
    </div>}
  </div>
}
