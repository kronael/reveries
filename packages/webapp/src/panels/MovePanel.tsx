import { useEffect, useState } from 'react'
import { request } from '../api/api'
import { useAppContext } from '../AppContext'
import { plural } from '../utils/format'

export function MovePanel() {
  const {page, selected, moving, moveError: error, setMoveError, moveSelected} = useAppContext()
  const [folders, setFolders] = useState<string[]>()
  const [day] = useState(() => page.items.filter(item => selected.has(item.id)).map(item => item.date.slice(0, 10)).sort()[0])
  useEffect(() => {
    setMoveError('')
    request<string[]>('api/move').then(setFolders, reason => setMoveError(reason.message))
    return () => setMoveError('')
  }, [])
  const move = (folder: string) => void moveSelected(['folder', folder],
    `${plural(selected.size, 'photo')} moved to ${folder}${folder === 'Trash' ? `, to be deleted after ${window.__homeGallery?.user?.trashDays} days` : ''}`)

  return <form onSubmit={event => {
    event.preventDefault()
    move(new FormData(event.currentTarget).get('folder') as string)
  }}>
    <fieldset className="move" disabled={moving || !selected.size}>
      <p>{plural(selected.size, 'photo')} selected</p>
      <div className="tag-input"><input name="folder" aria-label="New folder" defaultValue={day} autoComplete="off" />
        <button className="primary">New folder</button></div>
      {error && <p role="alert">{error}</p>}
      {!page.inTrash &&
        <button type="button" className="failed" onClick={() => move('Trash')}>Trash</button>}
      {!folders && !error && <p role="status">Loading folders…</p>}
      {folders?.map(folder => <button key={folder} type="button" onClick={() => move(folder)}>{folder}</button>)}
    </fieldset>
  </form>
}
