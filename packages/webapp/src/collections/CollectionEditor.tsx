import { useReducer, useState } from 'react'

import { useEntryStore } from '../store/entry-store'
import { type Collection, saveCollection } from './api'

interface Props {
  collection: Collection
  onSave: (collection: Collection) => Promise<void>
  onCancel: () => void
}

type Action =
  | {type: 'name', name: string}
  | {type: 'kind', kind: Collection['kind']}
  | {type: 'toggle', id: string}
  | {type: 'move', index: number, direction: -1 | 1}

function reduce(collection: Collection, action: Action) {
  switch (action.type) {
    case 'name': return {...collection, name: action.name}
    case 'kind': return {...collection, kind: action.kind}
    case 'toggle': return {...collection, entryIds: collection.entryIds.includes(action.id)
      ? collection.entryIds.filter(id => id !== action.id)
      : collection.entryIds.concat(action.id)}
    case 'move': {
      const entryIds = collection.entryIds.slice()
      const other = action.index + action.direction
      if (other < 0 || other >= entryIds.length)
        return collection
      const current = entryIds[action.index]
      entryIds[action.index] = entryIds[other]
      entryIds[other] = current
      return {...collection, entryIds}
    }
  }
}

export function CollectionEditor({collection, onSave, onCancel}: Props) {
  const [draft, dispatch] = useReducer(reduce, collection)
  const [status, setStatus] = useState<{saving: boolean, error: string}>({saving: false, error: ''})
  const entries = useEntryStore(state => state.allEntries)
  const byId = useEntryStore(state => state.id2Entries)

  async function save(event: React.FormEvent) {
    event.preventDefault()
    setStatus({saving: true, error: ''})
    try {
      await onSave(await saveCollection(draft))
    } catch (error) {
      setStatus({saving: false, error: error instanceof Error ? error.message : String(error)})
    }
  }

  return (
    <form onSubmit={save} className="space-y-4">
      <label>Name <input required maxLength={256} value={draft.name}
        onChange={event => dispatch({type: 'name', name: event.target.value})} /></label>
      <label>Kind <select value={draft.kind} onChange={event => dispatch({
        type: 'kind', kind: event.target.value === 'slideshow' ? 'slideshow' : 'album',
      })}>
        <option value="album">Album</option>
        <option value="slideshow">Slideshow</option>
      </select></label>
      <fieldset disabled={status.saving}>
        <legend>Choose media in playback order</legend>
        {entries.map(entry => <label className="block" key={entry.id}>
          <input type="checkbox" checked={draft.entryIds.includes(entry.id)}
            onChange={() => dispatch({type: 'toggle', id: entry.id})} />
          {entry.files[0]?.filename || entry.shortId}
        </label>)}
      </fieldset>
      <ol aria-label="Collection order">
        {draft.entryIds.map((id, index) => <li key={id}>
          {byId[id]?.files[0]?.filename || 'Missing media'}
          <button type="button" aria-label={`Move item ${index + 1} up`}
            disabled={status.saving || index === 0}
            onClick={() => dispatch({type: 'move', index, direction: -1})}>Up</button>
          <button type="button" aria-label={`Move item ${index + 1} down`}
            disabled={status.saving || index === draft.entryIds.length - 1}
            onClick={() => dispatch({type: 'move', index, direction: 1})}>Down</button>
          <button type="button" aria-label={`Remove item ${index + 1}`}
            disabled={status.saving}
            onClick={() => dispatch({type: 'toggle', id})}>Remove</button>
        </li>)}
      </ol>
      {status.error && <p role="alert">{status.error}</p>}
      <button type="submit" disabled={status.saving}>{status.saving ? 'Saving' : 'Save collection'}</button>
      <button type="button" disabled={status.saving} onClick={onCancel}>Cancel</button>
    </form>
  )
}
