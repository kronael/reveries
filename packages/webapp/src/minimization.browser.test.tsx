import { screen, waitFor, within } from '@testing-library/react'
import { describe, expect, it } from 'vitest'
import { userEvent } from 'vitest/browser'
import { http, HttpResponse } from 'msw'
import { findTile, renderGallery, menuAction, tile } from './test/gallery'
import { imageEntry, item, searchPage, suggested } from './test/fixtures'
import { worker } from './test/server'
import type { TagEvent } from './api/models'

function seed() {
  window.__homeGallery = {disabled: ['serverEvents'], searchQuery: '',
    searchPage: searchPage(['one', 'two', 'three'].map(id => item({id})))}
}

describe('minimal gallery tasks', () => {
  /** Clearing a desktop query restores all photos through one visible action. */
  it('clears a desktop search without a duplicate query strip', async () => {
    seed()
    renderGallery('/search/tag%3Asummer')
    expect(screen.queryByRole('button', {name: 'Search', expanded: false})).toBeNull()
    expect(screen.getAllByRole('textbox')).toHaveLength(1)
    await userEvent.click(screen.getByRole('button', {name: 'Clear search'}))
    await waitFor(() => expect(screen.getByLabelText('Current URL').textContent).toBe('/'))
    expect(screen.queryByRole('textbox')).toBeNull()
  })

  /** Completed writes remain tied to their targets after changing the viewed photo. */
  it.each([false, true])('scopes a tag acknowledgement after navigation, delayed: %s', async delayed => {
    seed()
    let finish: () => void = () => {}
    const completed = new Promise<void>(resolve => { finish = resolve })
    worker.use(http.post('*/api/events', async () => {
      if (delayed) await completed
      return new HttpResponse(null, {status: 204})
    }))
    renderGallery('/view/one')
    await menuAction('Edit tags')
    await userEvent.fill(screen.getByRole('combobox', {name: 'Add tag'}), 'holiday')
    await userEvent.click(screen.getByRole('button', {name: 'Add'}))
    if (delayed) await screen.findByRole('button', {name: /adding holiday to/})
    else await screen.findByText('holiday added to 1 photo.')
    await userEvent.click(screen.getByRole('button', {name: 'Done'}))
    await userEvent.click(screen.getByRole('button', {name: 'Next photo'}))
    await waitFor(() => expect(screen.getByLabelText('Current URL').textContent).toBe('/view/two'))
    await menuAction('Edit tags')
    finish()
    await waitFor(() => expect(screen.queryByRole('button', {name: /adding holiday to/})).toBeNull())
    expect(screen.queryByText('holiday added to 1 photo.')).toBeNull()
  })

  /** One-result viewers omit navigation controls and redundant context actions. */
  it('shows only useful actions for a single unfiltered result', async () => {
    seed()
    window.__homeGallery!.searchPage = searchPage([item({id: 'one'})])
    renderGallery('/view/one')
    await screen.findByRole('img', {name: 'Trips/Summer image.jpg'})
    expect(screen.queryByRole('button', {name: /Next photo|Previous photo/})).toBeNull()
    await menuAction('Details')
    expect(screen.queryByRole('button', {name: 'Show in all photos'})).toBeNull()
  })

  /** Viewer search leaves its old query and returns to the new results after inspection. */
  it('searches globally from a viewer and returns to the new result list', async () => {
    seed()
    const queries: string[] = []
    const scopes: string[] = []
    worker.use(http.get('*/api/search.json', ({request}) => {
      queries.push(new URL(request.url).searchParams.get('q') || '')
      return HttpResponse.json(searchPage([item({id: 'result'})]))
    }), http.get('*/api/suggest.json', ({request}) => {
      scopes.push(new URL(request.url).searchParams.get('q') || '')
      return HttpResponse.json(suggested)
    }))
    renderGallery('/view/one?q=tag:old')
    await userEvent.click(screen.getByRole('button', {name: 'Home'}))
    await userEvent.click(await screen.findByRole('button', {name: 'Search'}))
    await userEvent.fill(screen.getByRole('textbox', {name: 'Search photos, tags, places'}), 'boat')
    await userEvent.keyboard('{Enter}')
    await userEvent.click(await findTile('result'))
    await userEvent.keyboard('{Escape}')
    await waitFor(() => expect(screen.getByLabelText('Current URL').textContent).toBe('/search/boat'))
    expect(queries).toContain('boat')
    expect(queries).not.toContain('tag:old boat')
    expect(scopes.length).toBeGreaterThan(0)
    expect(scopes.every(scope => scope === '')).toBe(true)
  })

  /** Choosing targets is explicit and Add submits one durable event to those targets. */
  it('selects three photos before opening the editor and records the explicit Add', async () => {
    seed()
    const events: TagEvent[] = []
    worker.use(http.post('*/api/events', async ({request}) => {
      events.push(await request.json() as TagEvent)
      return new HttpResponse(null, {status: 204})
    }))
    renderGallery('/photos?q=')
    await menuAction('Select photos')
    for (const id of ['one', 'two', 'three'])
      await userEvent.click(tile(id)!)
    expect(screen.queryByRole('complementary')).toBeNull()
    expect(screen.getByText('3 selected')).toBeTruthy()
    await userEvent.click(screen.getByRole('button', {name: 'Edit tags'}))
    await userEvent.fill(screen.getByRole('combobox', {name: 'Add tag'}), 'holiday')
    expect(events).toEqual([])
    await userEvent.click(screen.getByRole('button', {name: 'Add'}))
    await screen.findByText('holiday added to 3 photos.')
    expect(events).toHaveLength(1)
    expect(events[0].targetIds).toEqual(['one', 'two', 'three'])
    await userEvent.click(screen.getByRole('button', {name: 'Done'}))
    await userEvent.click(tile('two')!)
    await waitFor(() => expect(screen.getByLabelText('Current URL').textContent).toBe('/view/two'))
  })

  it('shows the text in a photo as selectable lines under one heading', async () => {
    seed()
    const plugin = {inferenceVision: {text: {data: 'PRAHA\nHLAVNÍ NÁDRAŽÍ'}}}
    worker.use(http.get('*/api/entry/:id', () => HttpResponse.json(imageEntry({id: 'one', plugin}))))
    renderGallery('/view/one')
    await menuAction('Details')
    expect(await screen.findByRole('heading', {name: 'Text in the photo'})).toBeTruthy()
    const text = screen.getByText(/HLAVNÍ NÁDRAŽÍ/)
    expect(text.innerText).toBe('PRAHA\nHLAVNÍ NÁDRAŽÍ')
    expect(getComputedStyle(text).userSelect).not.toBe('none')
  })

  it('shows no text heading for a photo without text', async () => {
    seed()
    const plugin = {inferenceVision: {text: {data: ''}}}
    worker.use(http.get('*/api/entry/:id', () => HttpResponse.json(imageEntry({id: 'one', plugin}))))
    renderGallery('/view/one')
    await menuAction('Details')
    await screen.findByText('Technical details')
    expect(screen.queryByRole('heading', {name: 'Text in the photo'})).toBeNull()
  })

  /** Useful metadata remains visible without sentinel values or duplicate downloads. */
  it('keeps metadata and original choices in their single owning surfaces', async () => {
    seed()
    window.__homeGallery!.sources = [{indexName: 'Camera roll', downloadable: true}]
    worker.use(http.get('*/api/entry/:id', () => HttpResponse.json(imageEntry({id: 'one',
      make: 'unknown', model: 'Unknown', focalLength: -1, iso: 200,
      files: ['image.jpg', 'image.raw'].map(filename => ({index: 'Camera roll', filename, type: 'image', size: 2048})),
    }))))
    renderGallery('/view/one')
    await menuAction('Details')
    const summary = await screen.findByText('Technical details')
    expect(summary.closest('details')!.open).toBe(false)
    await userEvent.click(summary)
    expect(screen.getByText('ISO 200').getBoundingClientRect().height).toBeGreaterThan(0)
    expect(screen.getByRole('heading', {name: 'Files'})).toBeTruthy()
    const details = within(screen.getByRole('region', {name: 'Details'}))
    expect(details.queryByText(/unknown|Focal length/i)).toBeNull()
    expect(details.queryByRole('link', {name: /Download/})).toBeNull()
    await userEvent.click(screen.getByText('Download'))
    expect(screen.getByRole('link', {name: 'image.raw'}).getAttribute('href')).toContain('image.raw')
    expect(screen.getByRole('link', {name: 'image.jpg'}).getAttribute('href')).toContain('image.jpg')
  })
})
