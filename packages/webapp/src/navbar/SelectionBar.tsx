import { useAppContext } from '../AppContext'
import { sameMoment } from '../list/moments'
import { isTrashQuery } from '../routes'

export function SelectionBar() {
  const {config, route, moved, selected, setSelected, page, openPanel} = useAppContext()
  const trashed = isTrashQuery(route.query)
  return <div className="selection-actions">
    <span role="status">{!selected.size && moved || `${selected.size} selected`}</span>
    {!trashed && <button disabled={!selected.size} onClick={() => openPanel('tag')}>Edit tags</button>}
    {window.__homeGallery?.user?.move && <button disabled={!selected.size} onClick={() => openPanel('move', true)}>Move</button>}
    {selected.size > 0 && !trashed && config.sources?.some(source => source.downloadable) &&
      <button onClick={() => openPanel('zip', true)}>Download</button>}
    {selected.size > 0 && <button onClick={() => setSelected(sameMoment(page.items, selected))}>Same moment</button>}
    {selected.size > 0 ? <button onClick={() => setSelected(new Set())}>Clear selection</button> :
      <button onClick={() => setSelected(new Set(page.items.map(item => item.id)))}>Select all loaded</button>}
    <button onClick={() => openPanel(null)}>Done</button>
  </div>
}
