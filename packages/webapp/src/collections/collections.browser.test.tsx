import { render, screen, waitFor, within } from '@testing-library/react'
import { http, HttpResponse } from 'msw'
import { MemoryRouter, Route, Routes } from 'react-router-dom'
import { SWRConfig } from 'swr'
import { describe, expect, it } from 'vitest'
import { userEvent } from 'vitest/browser'

import { useEntryStore } from '../store/entry-store'
import { useEventStore } from '../store/event-store'
import { imageEntry } from '../test/fixtures'
import { worker } from '../test/server'
import { CollectionEditor } from './CollectionEditor'
import { CollectionPlayer } from './CollectionPlayer'
import { CollectionView } from './CollectionView'
import { Collections } from './Collections'
import type { Collection } from './api'

const firstId = 'aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa'
const secondId = 'bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb'
const missingId = 'cccccccccccccccccccccccccccccccccccccccc'

function seedEntries() {
  useEntryStore.getState().addEntries([
    imageEntry({id: firstId, shortId: firstId.slice(0, 12),
      files: [{index: 'Photos', filename: 'First.jpg', size: 2048, type: 'image'}]}),
    imageEntry({id: secondId, shortId: secondId.slice(0, 12),
      files: [{index: 'Photos', filename: 'Second.jpg', size: 2048, type: 'image'}]}),
  ])
}

describe('collection elements', () => {
  /** A failed save leaves the reordered draft visible and a retry persists that order. */
  it('reorders real media controls and shows failed saves', async () => {
    seedEntries()
    let attempts = 0
    let saved: unknown
    worker.use(http.put('*/api/collections/trip', async ({request}) => {
      const data = await request.json()
      attempts++
      return attempts === 1
        ? HttpResponse.json({error: 'storage unavailable'}, {status: 500})
        : HttpResponse.json(data)
    }))
    const collection: Collection = {
      id: 'trip', name: 'Trip', kind: 'album', entryIds: [firstId, secondId],
    }
    render(<CollectionEditor collection={collection} onCancel={() => {}}
      onSave={async collection => { saved = collection }} />)
    await userEvent.click(screen.getByRole('button', {name: 'Move item 2 up'}))
    const ordered = within(screen.getByRole('list', {name: 'Collection order'}))
      .getAllByRole('listitem')
    expect(ordered[0].textContent).toContain('Second.jpg')
    await userEvent.click(screen.getByRole('button', {name: 'Save collection'}))
    expect((await screen.findByRole('alert')).textContent).toContain('storage unavailable')
    expect(saved).toBeUndefined()
    await userEvent.click(screen.getByRole('button', {name: 'Save collection'}))
    await waitFor(() => expect(saved).toEqual({...collection, entryIds: [secondId, firstId]}))
    expect(attempts).toBe(2)
  })

  /** Playback follows saved member order, skips missing media, and advances after Play. */
  it('plays saved media order and skips missing members', async () => {
    seedEntries()
    const collection: Collection = {
      id: 'trip', name: 'Trip', kind: 'slideshow', entryIds: [secondId, missingId, firstId],
    }
    render(<MemoryRouter><CollectionPlayer collection={collection} /></MemoryRouter>)
    expect(screen.getByRole('status').textContent).toBe('1 of 2: Second.jpg')
    await userEvent.click(screen.getByRole('button', {name: 'Next'}))
    expect(screen.getByRole('status').textContent).toBe('2 of 2: First.jpg')
    await userEvent.click(screen.getByRole('button', {name: 'Play'}))
    await waitFor(() => expect(screen.getByRole('status').textContent)
      .toBe('1 of 2: Second.jpg'), {timeout: 6000})
    await userEvent.click(screen.getByRole('button', {name: 'Pause'}))
    expect(screen.getByRole('button', {name: 'Play'})).toBeTruthy()
  }, 10000)

  /** A collection load error stays visible until Retry receives a valid list. */
  it('loads the real collection list and recovers from a visible error', async () => {
    let attempts = 0
    worker.use(http.get('*/api/collections.json', () => {
      attempts++
      return attempts === 1
        ? HttpResponse.json({error: 'database unavailable'}, {status: 503})
        : HttpResponse.json([{id: 'trip', name: 'Trip', kind: 'album', entryIds: [firstId]}])
    }))
    render(<SWRConfig value={{provider: () => new Map()}}>
      <MemoryRouter><Collections /></MemoryRouter>
    </SWRConfig>)
    expect((await screen.findByRole('alert')).textContent).toContain('database unavailable')
    await userEvent.click(screen.getByRole('button', {name: 'Retry'}))
    expect(await screen.findByRole('link', {name: 'Trip'})).toBeTruthy()
    expect(attempts).toBe(2)
  })

  /** A read-only export lists saved collections and shows a disabled create control. */
  it('disables collection creation in a read-only export', async () => {
    window.__homeGallery = {disabled: ['edit']}
    worker.use(http.get('*/api/collections.json', () => HttpResponse.json([
      {id: 'trip', name: 'Trip', kind: 'album', entryIds: [firstId]},
    ])))
    render(<SWRConfig value={{provider: () => new Map()}}>
      <MemoryRouter><Collections /></MemoryRouter>
    </SWRConfig>)
    expect(await screen.findByRole('link', {name: 'Trip'})).toBeTruthy()
    expect(screen.getByText('This gallery is read-only. Collection changes are disabled.')).toBeTruthy()
    expect(screen.getByRole('button', {name: 'Create collection'}).hasAttribute('disabled')).toBe(true)
  })

  /** A read-only saved collection still plays while its edit and delete controls stay disabled. */
  it('plays a saved collection without exposing mutations in a read-only export', async () => {
    seedEntries()
    window.__homeGallery = {disabled: ['edit']}
    worker.use(http.get('*/api/collections.json', () => HttpResponse.json([
      {id: 'trip', name: 'Trip', kind: 'slideshow', entryIds: [secondId, missingId]},
    ])))
    render(<SWRConfig value={{provider: () => new Map()}}>
      <MemoryRouter initialEntries={['/collections/trip']}>
        <Routes><Route path="/collections/:id" element={<CollectionView />} /></Routes>
      </MemoryRouter>
    </SWRConfig>)
    expect(await screen.findByRole('heading', {name: 'Trip'})).toBeTruthy()
    expect(screen.getByRole('status').textContent).toBe('1 of 1: Second.jpg')
    expect(screen.getByRole('button', {name: 'Edit collection'}).hasAttribute('disabled')).toBe(true)
    expect(screen.getByRole('button', {name: 'Delete collection'}).hasAttribute('disabled')).toBe(true)
  })

  /** A direct create URL in a read-only export shows no collection editor. */
  it('blocks direct collection creation in a read-only export', async () => {
    window.__homeGallery = {disabled: ['edit']}
    worker.use(http.get('*/api/collections.json', () => HttpResponse.json([])))
    render(<SWRConfig value={{provider: () => new Map()}}>
      <MemoryRouter initialEntries={['/collections/new']}>
        <Routes><Route path="/collections/:id" element={<CollectionView />} /></Routes>
      </MemoryRouter>
    </SWRConfig>)
    expect(await screen.findByRole('heading', {name: 'Create collection'})).toBeTruthy()
    expect(screen.getByRole('button', {name: 'Create collection'}).hasAttribute('disabled')).toBe(true)
    expect(screen.queryByRole('button', {name: 'Save collection'})).toBeNull()
  })

  /** A collection whose ID matches a media ID cannot alter that media's tag projection. */
  it('keeps collection events outside the browser tag reducer', () => {
    seedEntries()
    const entry = useEntryStore.getState().id2Entries[firstId]
    useEventStore.getState().addEvents([{
      type: 'userAction', id: 'collection-event', targetIds: [firstId],
      actions: [{action: 'putCollection', value: 'collection'}],
    }])
    expect(entry.appliedEventIds).toBeUndefined()
    expect(entry.tags).toEqual(['summer'])
  })
})
