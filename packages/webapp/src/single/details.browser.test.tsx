import { render, screen, waitFor } from '@testing-library/react'
import { HttpResponse, http } from 'msw'
import { describe, expect, it } from 'vitest'
import { userEvent } from 'vitest/browser'

import { SingleTagDialogProvider } from '../dialog/tag-dialog-provider'
import { useEntryStore } from '../store/entry-store'
import { imageEntry } from '../test/fixtures'
import { worker } from '../test/server'
import { Details } from './Details'

const saveTyped = async (text: string) => {
  const entry = imageEntry({tags: ['summer']})
  useEntryStore.getState().addEntries([entry])
  window.__homeGallery = {disabled: []}
  const bodies: string[] = []
  worker.use(http.post('*/api/events', async ({request}) => {
    bodies.push(await request.text())
    return new HttpResponse('saved', {status: 200})
  }))
  render(<SingleTagDialogProvider><Details entry={entry} dispatch={() => undefined} /></SingleTagDialogProvider>)
  await userEvent.click(screen.getByRole('button', {name: 'Edit tags'}))
  await userEvent.fill(screen.getByRole('textbox', {name: 'Tags'}), text)
  await userEvent.keyboard('{Enter}')
  await userEvent.click(screen.getByRole('button', {name: 'Save Tags'}))
  return bodies
}

describe('single tag dialog', () => {
  it.fails('RV126: "-summer" removes summer when saved', async () => {
    const bodies = await saveTyped('-summer')
    await waitFor(() => expect(bodies.length).toBe(1))
    expect(JSON.parse(bodies[0]).actions).toEqual([{action: 'removeTag', value: 'summer'}])
  })

  it.fails('RV126: "-fresh" never adds a tag called fresh', async () => {
    const bodies = await saveTyped('-fresh')
    await new Promise(r => setTimeout(r, 400))
    const actions = bodies.length ? JSON.parse(bodies[0]).actions : []
    expect(actions).not.toContainEqual({action: 'addTag', value: 'fresh'})
  })
})

describe('geo details', () => {
  it.fails('RV168: an entry on the equator keeps its map link', () => {
    const entry = imageEntry({latitude: 0, longitude: 10})
    render(<SingleTagDialogProvider><Details entry={entry} dispatch={() => undefined} /></SingleTagDialogProvider>)
    expect(screen.getByRole('button', {name: '0.0000,10.0000 (open map)'})).not.toBeNull()
  })
})
