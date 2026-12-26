import { useEffect, useState } from 'react'
import { request } from '../api/api'
import { useAppContext } from '../AppContext'
import { plural } from '../utils/format'
import { isTrashQuery } from '../routes'

export function MovePanel() {
  const {page, selected, route, finishMove} = useAppContext()
  const [folders, setFolders] = useState<string[]>()
  const [error, setError] = useState('')
  const [moving, setMoving] = useState(false)
  const [day] = useState(() => page.items.filter(item => selected.has(item.id)).map(item => item.date.slice(0, 10)).sort()[0])
  useEffect(() => { request<string[]>('api/move').then(setFolders, reason => setError(reason.message)) }, [])

  async function move(folder: string) {
    setMoving(true)
    setError('')
    try {
      await request('api/move', {method: 'POST',
        body: new URLSearchParams([['folder', folder], ...[...selected].map(id => ['id', id])])})
      const fate = folder === 'Trash' ? `, to be deleted after ${window.__homeGallery?.user?.trashDays} days` : ''
      finishMove(`${plural(selected.size, 'photo')} moved to ${folder}${fate}`)
    } catch (reason) {
      setError((reason as Error).message)
      setMoving(false)
    }
  }

  return <form onSubmit={event => {
    event.preventDefault()
    void move(new FormData(event.currentTarget).get('folder') as string)
  }}>
    <fieldset className="move" disabled={moving || !selected.size}>
      <p>{plural(selected.size, 'photo')} selected</p>
      <div className="tag-input"><input name="folder" aria-label="New folder" defaultValue={day} autoComplete="off" />
        <button className="primary">New folder</button></div>
      {error && <p role="alert">{error}</p>}
      {!isTrashQuery(route.query) &&
        <button type="button" className="failed" onClick={() => void move('Trash')}>Trash</button>}
      {!folders && !error && <p role="status">Loading folders…</p>}
      {folders?.map(folder => <button key={folder} type="button" onClick={() => void move(folder)}>{folder}</button>)}
    </fieldset>
  </form>
}
