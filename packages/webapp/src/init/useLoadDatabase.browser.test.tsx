import { act, render, screen, waitFor } from '@testing-library/react'
import { HttpResponse, delay, http } from 'msw'
import { MemoryRouter } from 'react-router-dom'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'

import { AppContextProvider } from '../AppContext'
import { eventBus } from '../api/ApiService'
import { SearchInput } from '../navbar/SearchInput'
import { type Treelike, type TreelikeChild } from '../offline'
import { useEntryStore } from '../store/entry-store'
import { useEventStore } from '../store/event-store'
import { useSearchStore } from '../store/search-store'
import { imageEntry } from '../test/fixtures'
import { worker } from '../test/server'
import LoadDatabaseAndEvents from './LoadDatabaseAndEvents'
import { useLoadDatabase } from './useLoadDatabase'

const DatabaseHarness = () => {
  useLoadDatabase()
  const count = useEntryStore(state => state.allEntries.length)
  return (
    <>
      <SearchInput focus={false} />
      <output aria-label="Entry count">{count}</output>
    </>
  )
}

const DatabaseState = () => {
  const allEntries = useEntryStore(state => state.allEntries)
  const entries = useEntryStore(state => state.entries)
  return (
    <>
      <SearchInput focus={false} />
      <output aria-label="All entries">
        {allEntries.map(entry => entry.id).join(',')}
      </output>
      <output aria-label="Search results">
        {entries.map(entry => entry.id).join(',')}
      </output>
    </>
  )
}

const renderProductionHooks = () => render(
  <MemoryRouter>
    <AppContextProvider>
      <LoadDatabaseAndEvents>
        <DatabaseState />
      </LoadDatabaseAndEvents>
    </AppContextProvider>
  </MemoryRouter>,
)

describe('database reload lifecycle', () => {
  beforeEach(clearTrees)

  afterEach(() => {
    vi.unstubAllGlobals()
  })

  /** An initial offline failure stays visible, then a reload recovers and cleanup stops events. */
  it('recovers an initial offline failure and removes its listener', async () => {
    let fail = true
    let requests = 0
    let pagedRequests = 0
    worker.use(http.get('*/api/database/tree/root.json', () => {
      requests++
      return fail
        ? HttpResponse.json({error: 'database unavailable'}, {status: 503})
        : HttpResponse.json({
            type: 'tree',
            hash: 'stable-root',
            data: [{
              type: 'entry',
              hash: 'stable-entry-hash',
              name: 'stable-entry',
              data: imageEntry({
                id: 'stable-entry',
                hash: 'stable-entry-hash',
                shortId: 'stable-entry',
              }),
            }],
          })
    }), http.get('*/api/database.json', () => {
      pagedRequests++
      return HttpResponse.json({data: []})
    }))
    window.__homeGallery = {disabled: ['events', 'serverEvents', 'worker']}
    const view = render(
      <MemoryRouter>
        <DatabaseHarness />
      </MemoryRouter>,
    )
    expect((await screen.findByRole('alert')).textContent).toContain(
      'Failed to load database: Failed to fetch tree root',
    )
    expect(screen.getByLabelText('Entry count').textContent).toBe('0')
    expect(requests).toBe(1)
    expect(pagedRequests).toBe(0)

    fail = false
    act(() => eventBus.dispatch({type: 'server', action: 'databaseReloaded'}))
    await waitFor(() => {
      expect(screen.queryByRole('alert')).toBeNull()
      expect(screen.getByLabelText('Entry count').textContent).toBe('1')
    })
    expect(requests).toBe(2)
    expect(pagedRequests).toBe(0)

    view.unmount()
    const requestsAfterUnmount = requests
    act(() => eventBus.dispatch({type: 'server', action: 'databaseReloaded'}))
    await new Promise(resolve => setTimeout(resolve, 50))
    expect(requests).toBe(requestsAfterUnmount)
  })

  /** An initial paged failure recovers on reload and cleanup stops later events. */
  it('recovers an initial paged failure and removes its listener', async () => {
    let fail = true
    let requests = 0
    worker.use(http.get('*/api/database.json', () => {
      requests++
      return fail
        ? HttpResponse.json({error: 'database unavailable'}, {status: 503})
        : HttpResponse.json({data: []})
    }))
    window.__homeGallery = {
      disabled: ['events', 'serverEvents', 'worker', 'offlineDatabase'],
    }
    const view = render(
      <MemoryRouter>
        <DatabaseHarness />
      </MemoryRouter>,
    )
    expect((await screen.findByRole('alert')).textContent).toContain(
      'Unexpected status code of 503',
    )

    fail = false
    act(() => eventBus.dispatch({type: 'server', action: 'databaseReloaded'}))
    await waitFor(() => expect(screen.queryByRole('alert')).toBeNull())

    view.unmount()
    const requestsAfterUnmount = requests
    act(() => eventBus.dispatch({type: 'server', action: 'databaseReloaded'}))
    await new Promise(resolve => setTimeout(resolve, 50))
    expect(requests).toBe(requestsAfterUnmount)
  })

  /** Overlapping paged reloads publish the latest generation and recover an earlier failure. */
  it.each([false, true])('serializes paged reloads after an initial failure=%s', async failFirst => {
    const releaseFirst = deferred()
    let rootRequests = 0
    let activeRoots = 0
    let maxActiveRoots = 0
    worker.use(http.get('*/api/database.json', async ({request}) => {
      const offset = new URL(request.url).searchParams.get('offset')
      if (offset !== '0') return HttpResponse.json({data: []})
      const generation = ++rootRequests
      activeRoots++
      maxActiveRoots = Math.max(maxActiveRoots, activeRoots)
      if (generation === 1) await releaseFirst.promise
      activeRoots--
      if (generation === 1 && failFirst) {
        return HttpResponse.json({error: 'unavailable'}, {status: 503})
      }
      return HttpResponse.json({data: [imageEntry({
        id: generation === 1 ? 'deleted-entry' : 'current-entry',
      })]})
    }))
    window.__homeGallery = {
      disabled: ['events', 'serverEvents', 'worker', 'offlineDatabase'],
    }
    renderProductionHooks()
    await waitFor(() => expect(rootRequests).toBe(1))
    act(() => eventBus.dispatch({type: 'server', action: 'databaseReloaded'}))
    await delay(100)
    releaseFirst.resolve()
    await waitFor(() => expect(rootRequests).toBe(2))
    await waitFor(() => {
      expect(screen.getByLabelText('All entries').textContent).toBe('current-entry')
      expect(screen.queryByRole('alert')).toBeNull()
    })
    expect(maxActiveRoots).toBe(1)
  })

  /** A browser without IndexedDB loads entries through paged requests. */
  it('uses paged loading when IndexedDB is unavailable', async () => {
    let pagedRequests = 0
    let treeRequests = 0
    worker.use(
      http.get('*/api/database.json', () => {
        pagedRequests++
        return HttpResponse.json({data: []})
      }),
      http.get('*/api/database/tree/root.json', () => {
        treeRequests++
        return HttpResponse.json({error: 'unexpected'}, {status: 500})
      }),
    )
    vi.stubGlobal('indexedDB', undefined)
    window.__homeGallery = {disabled: ['events', 'serverEvents', 'worker']}
    const view = render(
      <MemoryRouter>
        <DatabaseHarness />
      </MemoryRouter>,
    )

    await waitFor(() => expect(pagedRequests).toBe(2))
    expect(treeRequests).toBe(0)
    expect(screen.queryByRole('alert')).toBeNull()
    view.unmount()
  })

  /** Bootstrap data plus a changed cached generation keeps server-deleted media absent after delayed work. */
  it('does not restore a deleted cached entry after the sync settles', async () => {
    await storeGeneration(tree(
      'cached-root',
      childEntry('kept-entry'),
      childEntry('deleted-entry'),
    ))
    const rootRequested = deferred()
    const releaseRoot = deferred()
    worker.use(http.get('*/api/database/tree/root.json', async () => {
      rootRequested.resolve()
      await releaseRoot.promise
      return HttpResponse.json(tree('server-root', childEntry('kept-entry')))
    }))
    window.__homeGallery = {
      disabled: ['events', 'serverEvents', 'worker'],
      entries: [imageEntry({
        id: 'deleted-entry',
        hash: 'deleted-entry-hash',
        shortId: 'deleted-entry',
      })],
    }
    useEventStore.setState({
      events: [{
        type: 'userAction',
        id: 'replayed-event',
        targetIds: ['kept-entry'],
        actions: [{action: 'addTag', value: 'replayed-tag'}],
      }],
      recentTags: [],
    })

    renderProductionHooks()
    await rootRequested.promise
    expect(screen.getByLabelText('All entries').textContent).toBe(
      'deleted-entry',
    )
    releaseRoot.resolve()

    await waitFor(() => {
      expect(screen.getByLabelText('All entries').textContent).toBe(
        'kept-entry',
      )
    })
    expect(
      useEntryStore.getState().id2Entries['kept-entry'].tags,
    ).toContain('replayed-tag')
    await new Promise(resolve => setTimeout(resolve, 750))
    expect(screen.getByLabelText('All entries').textContent).toBe(
      'kept-entry',
    )
    expect(screen.getByLabelText('Search results').textContent).toBe(
      'kept-entry',
    )
  })

  /** Bootstrap data renders first, then a complete paged generation removes a deleted media entry. */
  it('replaces bootstrap entries after paged loading completes', async () => {
    const releasePages = deferred()
    let pagedRequests = 0
    worker.use(http.get('*/api/database.json', async ({request}) => {
      pagedRequests++
      await releasePages.promise
      const offset = new URL(request.url).searchParams.get('offset')
      return HttpResponse.json({
        data: offset === '0' ? [imageEntry({
          id: 'kept-entry',
          hash: 'kept-entry-hash',
          shortId: 'kept-entry',
        })] : [],
      })
    }))
    window.__homeGallery = {
      disabled: ['events', 'serverEvents', 'worker', 'offlineDatabase'],
      entries: [imageEntry({
        id: 'deleted-entry',
        hash: 'deleted-entry-hash',
        shortId: 'deleted-entry',
      })],
    }

    renderProductionHooks()
    await waitFor(() => expect(pagedRequests).toBe(2))
    expect(screen.getByLabelText('All entries').textContent).toBe(
      'deleted-entry',
    )
    releasePages.resolve()

    await waitFor(() => {
      expect(screen.getByLabelText('All entries').textContent).toBe(
        'kept-entry',
      )
    })
  })

  /** A second gallery sharing IndexedDB publishes no cached metadata before its root authorizes the projection. */
  it('authorizes the current gallery before publishing a shared cache', async () => {
    await storeGeneration(tree('gallery-a-root', childEntry('gallery-a-entry')))
    const rootRequested = deferred()
    const releaseRoot = deferred()
    worker.use(http.get('*/api/database/tree/root.json', async () => {
      rootRequested.resolve()
      await releaseRoot.promise
      return HttpResponse.json(tree(
        'gallery-b-root',
        childEntry('gallery-b-entry'),
      ))
    }))
    window.__homeGallery = {
      disabled: ['events', 'serverEvents', 'worker'],
    }

    renderProductionHooks()
    await rootRequested.promise
    const entriesBeforeAuthorization = useEntryStore.getState().allEntries
    releaseRoot.resolve()

    expect(entriesBeforeAuthorization).toEqual([])
    await waitFor(() => {
      expect(screen.getByLabelText('All entries').textContent).toBe(
        'gallery-b-entry',
      )
    })
  })

  /** A successful changed query keeps a database failure visible until a database reload succeeds. */
  it('preserves a database failure across query success', async () => {
    let databaseFails = true
    worker.use(http.get('*/api/database/tree/root.json', async () => {
      await delay(50)
      return databaseFails
        ? HttpResponse.json({error: 'database unavailable'}, {status: 503})
        : HttpResponse.json(tree('recovered-root'))
    }))
    window.__homeGallery = {
      disabled: ['events', 'serverEvents', 'worker'],
      entries: [imageEntry({
        id: 'bootstrap-entry',
        hash: 'bootstrap-entry-hash',
        shortId: 'bootstrap-entry',
        tags: ['summer'],
      })],
    }
    renderProductionHooks()
    expect((await screen.findByRole('alert')).textContent).toContain(
      'Failed to load database: Failed to fetch tree root',
    )

    act(() => useSearchStore.getState().search({
      type: 'query',
      value: 'tag:missing',
    }))

    await waitFor(() => {
      expect(screen.getByLabelText('Search results').textContent).toBe('')
    })
    expect(screen.getByRole('alert').textContent).toContain(
      'Failed to load database: Failed to fetch tree root',
    )

    databaseFails = false
    act(() => eventBus.dispatch({type: 'server', action: 'databaseReloaded'}))
    await waitFor(() => expect(screen.queryByRole('alert')).toBeNull())
  })
})

function tree(hash: string, ...data: TreelikeChild[]): Treelike {
  return {type: 'tree', hash, data}
}

function childEntry(id: string): TreelikeChild {
  return {
    type: 'entry',
    hash: `${id}-hash`,
    name: id,
    data: imageEntry({id, hash: `${id}-hash`, shortId: id}),
  }
}

function deferred() {
  let resolve!: () => void
  const promise = new Promise<void>(done => {
    resolve = done
  })
  return {promise, resolve}
}

async function storeGeneration(root: Treelike) {
  const database = await openDatabase()
  await new Promise<void>((resolve, reject) => {
    const transaction = database.transaction('trees', 'readwrite')
    const store = transaction.objectStore('trees')
    store.put(root, root.hash)
    store.put(root, 'root')
    transaction.oncomplete = () => resolve()
    transaction.onabort = () => reject(transaction.error)
    transaction.onerror = () => reject(transaction.error)
  })
  database.close()
}

async function clearTrees() {
  const database = await openDatabase()
  await new Promise<void>((resolve, reject) => {
    const transaction = database.transaction('trees', 'readwrite')
    transaction.objectStore('trees').clear()
    transaction.oncomplete = () => resolve()
    transaction.onabort = () => reject(transaction.error)
    transaction.onerror = () => reject(transaction.error)
  })
  database.close()
}

function openDatabase() {
  return new Promise<IDBDatabase>((resolve, reject) => {
    const request = indexedDB.open('gallery', 2)
    request.onupgradeneeded = () => {
      if (!request.result.objectStoreNames.contains('trees')) {
        request.result.createObjectStore('trees')
      }
    }
    request.onsuccess = () => resolve(request.result)
    request.onerror = () => reject(request.error)
  })
}
