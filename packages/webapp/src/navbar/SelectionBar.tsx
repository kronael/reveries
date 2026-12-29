import { useAppContext } from '../AppContext'
import { sameMoment } from '../list/moments'
import { plural } from '../utils/format'

export function SelectionBar() {
  const {config, moved, moving, moveError, moveSelected, panel, selected, setSelected, page, openPanel} = useAppContext()
  const trashed = page.inTrash
  const canMove = window.__homeGallery?.user?.move
  return <div className="selection-actions">
    <div><span role="status">{selected.size ? `${selected.size} selected` : moved || 'Choose photos'}</span>
      {selected.size > 0 ? <button onClick={() => setSelected(new Set())}>Clear selection</button> :
        <button onClick={() => setSelected(new Set(page.items.map(item => item.id)))}>{page.items.length === page.total
          ? 'Select all' : `Select ${page.items.length.toLocaleString()} of ${page.total.toLocaleString()}`}</button>}
      <button onClick={() => openPanel(null)}>Done</button></div>
    <div>{trashed && canMove && <button disabled={!selected.size || moving}
      onClick={() => void moveSelected(['restore', '1'], `${plural(selected.size, 'photo')} put back`)}>Put back</button>}
    {!trashed && <button disabled={!selected.size} onClick={() => openPanel('tag')}>Edit tags</button>}
    {canMove && <button disabled={!selected.size || moving} onClick={() => openPanel('move', true)}>{trashed ? 'Move' : 'Move or delete'}</button>}
    {selected.size > 0 && !trashed && config.sources?.some(source => source.downloadable) &&
      <button onClick={() => openPanel('zip', true)}>Download</button>}
    {selected.size > 0 && <button title="Also select the photos taken up to 4 hours before and after" onClick={() => setSelected(sameMoment(page.items, selected))}>Select event</button>}</div>
    {panel !== 'move' && moveError && <p role="alert">{moveError}</p>}
  </div>
}
