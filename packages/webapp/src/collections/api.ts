import { useEffect } from 'react'
import useSWR from 'swr'

import { eventBus } from '../api/ApiService'
import { toAbsoluteUrl } from '../utils/toAbsoluteUrl'

export interface Collection {
  id: string
  name: string
  kind: 'album' | 'slideshow'
  entryIds: string[]
}

function isCollection(value: unknown): value is Collection {
  if (typeof value !== 'object' || value === null)
    return false
  return 'id' in value && typeof value.id === 'string'
    && 'name' in value && typeof value.name === 'string'
    && 'kind' in value && (value.kind === 'album' || value.kind === 'slideshow')
    && 'entryIds' in value && Array.isArray(value.entryIds)
    && value.entryIds.every(id => typeof id === 'string')
}

async function collectionRequest(path: string, init: RequestInit = {}) {
  const response = await fetch(toAbsoluteUrl(path), init)
  if (!response.ok)
    throw new Error(`Could not save or load collections: ${await response.text()}`)
  return response.json() as Promise<unknown>
}

async function loadCollections(path: string) {
  const data = await collectionRequest(path)
  if (!Array.isArray(data) || !data.every(isCollection))
    throw new Error('The server returned invalid collections')
  return data
}

export function useCollections() {
  const result = useSWR('api/collections.json', loadCollections, {
    shouldRetryOnError: false,
  })
  const { mutate } = result
  useEffect(() => eventBus.addEventListener('userAction', event => {
    if (event.actions?.some(action => (
      action.action === 'putCollection' || action.action === 'deleteCollection'
    )))
      void mutate()
  }), [mutate])
  return result
}

export async function saveCollection(collection: Collection) {
  const data = await collectionRequest(`api/collections/${encodeURIComponent(collection.id)}`, {
    method: 'PUT',
    headers: {'Content-Type': 'application/json'},
    body: JSON.stringify(collection),
  })
  if (!isCollection(data))
    throw new Error('The server returned an invalid collection')
  return data
}

export async function deleteCollection(id: string) {
  await collectionRequest(`api/collections/${encodeURIComponent(id)}`, {method: 'DELETE'})
}
