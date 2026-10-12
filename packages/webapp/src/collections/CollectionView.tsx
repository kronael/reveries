import { useState } from 'react'
import { Link, useNavigate, useParams } from 'react-router-dom'

import { useAppConfig } from '../config/useAppConfig'
import { useEntryStore } from '../store/entry-store'
import { type Collection, deleteCollection, useCollections } from './api'
import { CollectionEditor } from './CollectionEditor'
import { CollectionPlayer } from './CollectionPlayer'

export function CollectionView() {
  const { id } = useParams()
  const { data, error, isLoading, mutate } = useCollections()
  const [editing, setEditing] = useState(false)
  const [failure, setFailure] = useState('')
  const [newId] = useState(() => crypto.randomUUID())
  const byId = useEntryStore(state => state.id2Entries)
  const navigate = useNavigate()
  const readOnly = useAppConfig().disabled?.includes('edit') ?? false
  const collection = id === 'new'
    ? {id: newId, name: '', kind: 'album', entryIds: []} satisfies Collection
    : data?.find(value => value.id === id)

  async function saved(value: Collection) {
    await mutate()
    setEditing(false)
    navigate(`/collections/${value.id}`, {replace: true})
  }

  async function remove() {
    if (!collection)
      return
    try {
      await deleteCollection(collection.id)
      await mutate()
      navigate('/collections')
    } catch (error) {
      setFailure(error instanceof Error ? error.message : String(error))
    }
  }

  return (
    <main className="p-4 space-y-4">
      <Link to="/collections">Collections</Link>
      {isLoading && id !== 'new' && <p role="status">Loading collection</p>}
      {(error || failure) && <p role="alert">{error?.message || failure}</p>}
      {!isLoading && !error && !collection && <p role="alert">Collection not found</p>}
      {collection && <>
        <h1>{id === 'new' ? 'Create collection' : collection.name}</h1>
        {readOnly && <p>This gallery is read-only. Collection changes are disabled.</p>}
        {id === 'new' && readOnly
          ? <button type="button" disabled>Create collection</button>
          : editing || id === 'new'
          ? <CollectionEditor key={collection.id} collection={collection} onSave={saved}
            onCancel={() => id === 'new' ? navigate('/collections') : setEditing(false)} />
          : <>
            <button type="button" disabled={readOnly}
              onClick={() => setEditing(true)}>Edit collection</button>
            <button type="button" disabled={readOnly}
              onClick={() => void remove()}>Delete collection</button>
            <ol aria-label="Collection members">
              {collection.entryIds.map(member => <li key={member}>
                {byId[member]
                  ? <Link to={`/view/${byId[member].shortId}`}>{byId[member].files[0]?.filename || byId[member].shortId}</Link>
                  : <span>Missing media</span>}
              </li>)}
            </ol>
            <p>Playback skips missing media and keeps the saved order.</p>
            <CollectionPlayer key={collection.id} collection={collection} />
          </>}
      </>}
    </main>
  )
}
