import { useAppContext } from '../AppContext'
import { sameMoment } from '../list/moments'

export function SelectionBar() {
  const {config, moved, selected, setSelected, page, openPanel} = useAppContext()
  return <div className="selection-actions">
    <span role="status">{!selected.size && moved || `${selected.size} selected`}</span>
    <button disabled={!selected.size} onClick={() => openPanel('tag')}>Edit tags</button>
    {window.__homeGallery?.user?.move && <button disabled={!selected.size} onClick={() => openPanel('move', true)}>Move</button>}
    {selected.size > 0 && config.sources?.some(source => source.downloadable) &&
      <form method="post" action="api/zip">
        {[...selected].map(id => <input key={id} type="hidden" name="id" value={id} />)}
        <button type="submit">Download</button></form>}
    {selected.size > 0 && <button onClick={() => setSelected(sameMoment(page.items, selected))}>Same moment</button>}
    {selected.size > 0 ? <button onClick={() => setSelected(new Set())}>Clear selection</button> :
      <button onClick={() => setSelected(new Set(page.items.map(item => item.id)))}>Select all loaded</button>}
    <button onClick={() => openPanel(null)}>Done</button>
  </div>
}
