import { Link } from 'react-router-dom'

import { useAppConfig } from '../config/useAppConfig'
import { useCollections } from './api'

export function Collections() {
  const { data, error, isLoading, mutate } = useCollections()
  const readOnly = useAppConfig().disabled?.includes('edit') ?? false
  return (
    <main className="p-4 space-y-4">
      <Link to="/">All media</Link>
      <h1>Collections</h1>
      {readOnly
        ? <button type="button" disabled>Create collection</button>
        : <Link to="/collections/new">Create collection</Link>}
      {readOnly && <p>This gallery is read-only. Collection changes are disabled.</p>}
      {isLoading && <p role="status">Loading collections</p>}
      {error && <div role="alert">
        {error.message}
        <button type="button" onClick={() => void mutate()}>Retry</button>
      </div>}
      {data?.length === 0 && <p>No collections yet</p>}
      <ul>
        {data?.map(collection => <li key={collection.id}>
          <Link to={`/collections/${collection.id}`}>{collection.name}</Link>
          {' '}({collection.kind}, {collection.entryIds.length} media)
        </li>)}
      </ul>
    </main>
  )
}
