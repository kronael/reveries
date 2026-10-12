import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'

import { imageEntry } from '../test/fixtures'
import { createOfflineDatabase, type Treelike, type TreelikeChild } from '.'

describe('offline database sync', () => {
  beforeEach(clearTrees)

  afterEach(() => {
    vi.unstubAllGlobals()
  })

  /** A changed root after a missing child loads and publishes only the new generation. */
  it('restarts once when a missing child belongs to a replaced root', async () => {
    const oldRoot = tree('old-root', childTree('old-child'))
    const newRoot = tree('new-root', childTree('new-child'))
    const newChild = tree('new-child', childEntry('new-entry'))
    let rootRequests = 0
    const fetchMock = vi.fn(async (input: RequestInfo | URL) => {
      const hash = requestedHash(input)
      if (hash === 'root') {
        rootRequests++
        return json(rootRequests === 1 ? oldRoot : newRoot)
      }
      if (hash === 'old-child') return new Response(null, {status: 404})
      if (hash === 'new-child') return json(newChild)
      throw new Error(`Unexpected tree request ${hash}`)
    })
    vi.stubGlobal('fetch', fetchMock)
    const entries: string[] = []
    const database = createOfflineDatabase(location.href)
    database.onEntries = batch => entries.push(...batch.map(entry => entry.id))
    await database.open()

    await database.sync()

    expect(entries).toEqual(['new-entry'])
    expect(rootRequests).toBe(2)
    expect(await storedKeys()).toEqual(['new-child', 'new-root', 'root'])
    entries.length = 0
    await database.sync()
    expect(entries).toEqual(['new-entry'])
    expect(fetchMock.mock.calls.filter(([input]) => requestedHash(input) === 'new-child')).toHaveLength(1)
    database.close()
  })

  /** An unchanged root with a missing child rejects and does not publish a partial cache. */
  it('rejects a missing child when the server root is unchanged', async () => {
    const currentRoot = tree(
      'current-root',
      childEntry('direct-entry'),
      childTree('missing-child'),
    )
    let rootAvailable = true
    const fetchMock = vi.fn(async (input: RequestInfo | URL) => {
      const hash = requestedHash(input)
      if (hash === 'root') {
        return rootAvailable
          ? json(currentRoot)
          : new Response(null, {status: 404})
      }
      if (hash === 'missing-child') return new Response(null, {status: 404})
      throw new Error(`Unexpected tree request ${hash}`)
    })
    vi.stubGlobal('fetch', fetchMock)
    const entries: string[] = []
    const database = createOfflineDatabase(location.href)
    database.onEntries = batch => entries.push(...batch.map(entry => entry.id))
    await database.open()

    await expect(database.sync()).rejects.toThrow('Failed to fetch tree missing-child')
    expect(entries).toEqual([])

    rootAvailable = false
    await expect(database.sync()).resolves.toBeUndefined()
    expect(entries).toEqual([])
    database.close()
  })

  /** A second stale generation rejects without a third root read or a partial cache. */
  it('stops after one changed-root retry', async () => {
    const roots = [
      tree('first-root', childTree('first-missing')),
      tree('second-root', childTree('second-missing')),
    ]
    let rootRequests = 0
    const fetchMock = vi.fn(async (input: RequestInfo | URL) => {
      const hash = requestedHash(input)
      if (hash === 'root') return json(roots[Math.min(rootRequests++, 1)])
      return new Response(null, {status: 404})
    })
    vi.stubGlobal('fetch', fetchMock)
    const entries: string[] = []
    const database = createOfflineDatabase(location.href)
    database.onEntries = batch => entries.push(...batch.map(entry => entry.id))
    await database.open()

    await expect(database.sync()).rejects.toThrow('Failed to fetch tree second-missing')

    expect(rootRequests).toBe(2)
    expect(entries).toEqual([])
    database.close()
  })

  /** Two overlapping callers run complete sync operations in their call order. */
  it('serializes overlapping sync calls', async () => {
    const firstRoot = deferred<Response>()
    let rootRequests = 0
    const fetchMock = vi.fn(async (input: RequestInfo | URL) => {
      const hash = requestedHash(input)
      if (hash !== 'root') throw new Error(`Unexpected tree request ${hash}`)
      rootRequests++
      if (rootRequests === 1) return firstRoot.promise
      return json(tree('current-root'))
    })
    vi.stubGlobal('fetch', fetchMock)
    const database = createOfflineDatabase(location.href)
    await database.open()

    const first = database.sync()
    const second = database.sync()
    await vi.waitFor(() => expect(rootRequests).toBe(1))
    firstRoot.resolve(json(tree('current-root')))
    await Promise.all([first, second])

    expect(rootRequests).toBe(2)
    database.close()
  })

  /** A failed update keeps the last complete cache but requires current root authorization before replay. */
  it('keeps the active cache intact without unauthorized replay', async () => {
    const stableRoot = tree('stable-root', childTree('stable-child'))
    const failedRoot = tree(
      'failed-root',
      childTree('fetched-child'),
      childTree('missing-child'),
    )
    let root: Treelike | undefined = stableRoot
    const fetchMock = vi.fn(async (input: RequestInfo | URL) => {
      const hash = requestedHash(input)
      if (hash === 'root') {
        return root ? json(root) : new Response(null, {status: 404})
      }
      if (hash === 'stable-child') {
        return json(tree('stable-child', childEntry('stable-entry')))
      }
      if (hash === 'fetched-child') {
        return json(tree('fetched-child', childEntry('partial-entry')))
      }
      if (hash === 'missing-child') return new Response(null, {status: 404})
      throw new Error(`Unexpected tree request ${hash}`)
    })
    vi.stubGlobal('fetch', fetchMock)
    const entries: string[] = []
    const database = createOfflineDatabase(location.href)
    database.onEntries = batch => entries.push(...batch.map(entry => entry.id))
    await database.open()
    await database.sync()
    entries.length = 0

    root = failedRoot
    await expect(database.sync()).rejects.toThrow('Failed to fetch tree missing-child')
    expect(await storedKeys()).toEqual(['root', 'stable-child', 'stable-root'])
    entries.length = 0

    root = undefined
    await database.sync()
    expect(entries).toEqual([])

    root = stableRoot
    await database.sync()
    expect(entries).toEqual(['stable-entry'])
    database.close()
  })

  /** An authorized cache callback failure rejects after one complete generation publication. */
  it('propagates an authorized cache callback failure without fallback', async () => {
    const currentRoot = tree('current-root', childEntry('current-entry'))
    const fetchMock = vi.fn(async (input: RequestInfo | URL) => {
      const hash = requestedHash(input)
      if (hash === 'root') return json(currentRoot)
      throw new Error(`Unexpected tree request ${hash}`)
    })
    vi.stubGlobal('fetch', fetchMock)
    const database = createOfflineDatabase(location.href)
    await database.open()
    await database.sync()
    const onEntries = vi.fn(() => {
      throw new Error('Entry publication failed')
    })
    database.onEntries = onEntries

    await expect(database.sync()).rejects.toThrow('Entry publication failed')

    expect(onEntries).toHaveBeenCalledTimes(1)
    database.close()
  })
})

function tree(hash: string, ...data: TreelikeChild[]): Treelike {
  return {type: 'tree', hash, data}
}

function childTree(hash: string): TreelikeChild {
  return {type: 'tree', hash, name: hash}
}

function childEntry(id: string): TreelikeChild {
  return {
    type: 'entry',
    hash: `${id}-hash`,
    name: id,
    data: imageEntry({id, hash: `${id}-hash`, shortId: id}),
  }
}

function requestedHash(input: RequestInfo | URL) {
  const pathname = new URL(input instanceof Request ? input.url : input.toString()).pathname
  return pathname.match(/\/tree\/([^/]+)\.json$/)?.[1]
}

function json(tree: Treelike) {
  return Response.json(tree)
}

function deferred<T>() {
  let resolve!: (value: T) => void
  const promise = new Promise<T>(done => {
    resolve = done
  })
  return {promise, resolve}
}

async function clearTrees() {
  const database = await new Promise<IDBDatabase>((resolve, reject) => {
    const request = indexedDB.open('gallery', 2)
    request.onupgradeneeded = () => {
      if (!request.result.objectStoreNames.contains('trees')) {
        request.result.createObjectStore('trees')
      }
    }
    request.onsuccess = () => resolve(request.result)
    request.onerror = () => reject(request.error)
  })
  await new Promise<void>((resolve, reject) => {
    const transaction = database.transaction('trees', 'readwrite')
    transaction.objectStore('trees').clear()
    transaction.oncomplete = () => resolve()
    transaction.onabort = () => reject(transaction.error)
    transaction.onerror = () => reject(transaction.error)
  })
  database.close()
}

async function storedKeys() {
  const database = await new Promise<IDBDatabase>((resolve, reject) => {
    const request = indexedDB.open('gallery', 2)
    request.onsuccess = () => resolve(request.result)
    request.onerror = () => reject(request.error)
  })
  const keys = await new Promise<IDBValidKey[]>((resolve, reject) => {
    const request = database.transaction('trees').objectStore('trees').getAllKeys()
    request.onsuccess = () => resolve(request.result)
    request.onerror = () => reject(request.error)
  })
  database.close()
  return keys.map(String).sort()
}
