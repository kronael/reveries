import { screen, waitFor, within } from '@testing-library/react'
import { describe, expect, it } from 'vitest'
import { userEvent } from 'vitest/browser'
import { http, HttpResponse } from 'msw'
import { renderGallery, menuAction } from './test/gallery'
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
    await userEvent.click(screen.getByRole('button', {name: 'Search'}))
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
    if (delayed) await screen.findByRole('button', {name: 'Sending holiday'})
    else await screen.findByText('holiday added to 1 photos.')
    await userEvent.click(screen.getByRole('button', {name: 'Done'}))
    await userEvent.click(screen.getByRole('button', {name: 'Next photo'}))
    await waitFor(() => expect(screen.getByLabelText('Current URL').textContent).toBe('/view/two'))
    await menuAction('Edit tags')
    finish()
    await waitFor(() => expect(screen.queryByRole('button', {name: 'Sending holiday'})).toBeNull())
    expect(screen.queryByText('holiday added to 1 photos.')).toBeNull()
  })

  /** One-result viewers omit navigation controls and redundant context actions. */
  it('shows only useful actions for a single unfiltered result', async () => {
    seed()
    window.__homeGallery!.searchPage = searchPage([item({id: 'one'})])
    renderGallery('/view/one')
    await screen.findByRole('img', {name: 'Trips/Summer image.jpg'})
    expect(screen.queryByRole('button', {name: /Next photo|Previous photo/})).toBeNull()
    await menuAction('Show details')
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
    await userEvent.click(screen.getByRole('button', {name: 'Search'}))
    await userEvent.fill(screen.getByRole('textbox', {name: 'Search photos, tags, places'}), 'boat')
    await userEvent.keyboard('{Enter}')
    await userEvent.click(await screen.findByRole('button', {name: /Open .* result/}))
    await userEvent.click(screen.getByRole('button', {name: /Return/}))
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
      await userEvent.click(screen.getByRole('button', {name: new RegExp(`^Open .* ${id}$`)}))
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
    await userEvent.click(screen.getByRole('button', {name: /Open .* two/}))
    await waitFor(() => expect(screen.getByLabelText('Current URL').textContent).toBe('/view/two'))
  })

  /** Shared links expose only the current photo, including hotkeys and suggestion requests. */
  it('keeps a shared viewer within its photo scope', async () => {
    seed()
    const scopes: string[] = []
    worker.use(http.get('*/api/suggest.json', ({request}) => {
      scopes.push(new URL(request.url).searchParams.get('q') || '')
      return HttpResponse.json(suggested)
    }))
    renderGallery('/share/one')
    await screen.findByRole('img', {name: 'Trips/Summer image.jpg'})
    expect(screen.queryByRole('textbox')).toBeNull()
    expect(screen.queryByRole('button', {name: /Back|Next photo|Previous photo/})).toBeNull()
    await userEvent.keyboard('samc/')
    expect(screen.getByLabelText('Current URL').textContent).toBe('/share/one')
    await menuAction('Show details')
    expect(screen.queryByRole('button', {name: /Show on map|Show in all photos|summer|Find similar/})).toBeNull()
    await menuAction('Edit tags')
    await waitFor(() => expect(scopes).toEqual(['id:one']))
    await userEvent.click(screen.getByRole('button', {name: 'Done'}))
    expect(screen.getByLabelText('Current URL').textContent).toBe('/share/one')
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
    await menuAction('Show details')
    await screen.findByText('ISO 200')
    const details = within(screen.getByRole('complementary', {name: 'Details panel'}))
    expect(details.queryByText(/unknown|Focal length/i)).toBeNull()
    expect(details.queryByRole('link', {name: /Download/})).toBeNull()
    await userEvent.click(screen.getByRole('button', {name: 'Actions'}))
    await userEvent.click(screen.getByText('Download original'))
    expect(screen.getByRole('link', {name: 'image.raw'}).getAttribute('href')).toContain('image.raw')
    expect(screen.getByRole('link', {name: 'image.jpg'}).getAttribute('href')).toContain('image.jpg')
  })
})
