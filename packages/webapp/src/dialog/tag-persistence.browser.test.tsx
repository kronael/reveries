import { render, screen, waitFor } from '@testing-library/react'
import { HttpResponse, http } from 'msw'
import { describe, expect, it } from 'vitest'
import { userEvent } from 'vitest/browser'

import { eventBus } from '../api/ApiService'
import { SingleTagDialogProvider } from './tag-dialog-provider'
import { Details } from '../single/Details'
import { useEntryStore } from '../store/entry-store'
import { imageEntry } from '../test/fixtures'
import { worker } from '../test/server'

describe('tag persistence', () => {
  it('keeps a failed edit visible and retries without claiming it was saved', async () => {
    const entry = imageEntry()
    useEntryStore.getState().addEntries([entry])
    window.__homeGallery = {
      disabled: [],
      sources: [{indexName: 'Camera roll', downloadable: true}],
    }
    const base = document.createElement('base')
    base.dataset.testBase = 'true'
    base.href = '/gallery/'
    document.head.append(base)

    let attempts = 0
    const payloads: string[] = []
    const savedEvents: unknown[] = []
    const removeListener = eventBus.addEventListener('userAction', event => savedEvents.push(event))
    worker.use(http.post('*/api/events', async ({request}) => {
      attempts++
      payloads.push(await request.text())
      return attempts === 1
        ? new HttpResponse('database is read-only', {status: 500})
        : new HttpResponse('saved', {status: 200})
    }))

    render(
      <SingleTagDialogProvider>
        <Details entry={entry} dispatch={() => undefined} />
      </SingleTagDialogProvider>,
    )

    const download = screen.getByRole('link', {name: /download/i}) as HTMLAnchorElement
    expect(new URL(download.href).pathname).toBe('/gallery/api/sources/Camera%20roll/Trips/Summer%20image.jpg')

    await userEvent.click(screen.getByRole('button', {name: 'Edit tags'}))
    await userEvent.fill(screen.getByRole('textbox', {name: 'Tags'}), 'new-tag')
    await userEvent.click(screen.getByRole('button', {name: 'Save Tags'}))

    const alert = await screen.findByRole('alert')
    expect(alert.textContent).toContain('Could not save tags: database is read-only')
    expect(screen.getByRole('dialog')).not.toBeNull()
    expect(savedEvents).toHaveLength(0)
    expect(payloads[0]).toContain('new-tag')

    await userEvent.click(screen.getByRole('button', {name: 'Retry'}))
    await waitFor(() => expect(screen.queryByRole('dialog')).toBeNull())
    expect(attempts).toBe(2)
    expect(savedEvents).toHaveLength(1)
    removeListener()
  })
})
