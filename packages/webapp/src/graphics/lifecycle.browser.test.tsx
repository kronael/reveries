import { screen, waitFor } from '@testing-library/react'
import { beforeEach, describe, expect, it } from 'vitest'
import { userEvent } from 'vitest/browser'
import { delay, http, HttpResponse } from 'msw'
import { findTile, renderGallery } from '../test/gallery'
import { item, searchPage } from '../test/fixtures'
import { worker } from '../test/server'

const ids = ['a', 'b', 'c', 'd']
const cover = (id: string) => item({id, previews: [`${id}-image-preview-320.jpg`]})

function album(covers: string[], searchDelay = 0) {
  worker.use(
    http.get('*/files/held-*', async () => { await delay('infinite') }),
    http.get('*/api/suggest.json', ({request}) => {
      const params = new URL(request.url).searchParams
      if (params.get('browse') === 'home') return HttpResponse.json({
        categories: [{key: 'albums', title: 'Albums', count: 4, query: ''}]})
      if (!params.has('section')) return HttpResponse.json({offset: 0, total: 1,
        sections: [{key: '2024', title: '2024', count: 4, query: 'year:2024'}]})
      return HttpResponse.json({offset: 0, total: 1, groups: [{key: 'tag:trip', kind: 'tag',
        title: 'Trip', count: 4, query: 'tag:trip', covers: covers.map(cover)}]})
    }),
    http.get('*/api/search.json', async () => {
      await delay(searchDelay)
      return HttpResponse.json(searchPage(covers.map(id => item({id, previews: [`${id}-image-preview-320.jpg`]}))))
    }),
  )
}

async function open() {
  renderGallery('/browse/albums')
  const card = await screen.findByRole('link', {name: /Trip/})
  await waitFor(() => expect([...card.querySelectorAll('img')]
    .filter(image => image.complete && image.naturalWidth > 0).length).toBeGreaterThan(0))
  await userEvent.click(screen.getByRole('link', {name: /Trip/}))
  await waitFor(() => expect(screen.getByLabelText('Current URL').textContent).toBe('/photos?q=tag%3Atrip'),
    {interval: 5})
}

const overlay = () => document.querySelector('canvas[aria-hidden]')

/** A group mosaic unpacks into the matching photos of its stream when Animations is on. */
describe('mosaic unpack', () => {
  beforeEach(() => {
    localStorage.setItem('gallery-single-view', JSON.stringify({state: {reduceMotion: false}}))
  })

  /** Four ready cells draw on the overlay and hide only their destination photos until it ends. */
  it('unpacks four ready cells into their photos', async () => {
    album(ids)
    await open()
    await waitFor(() => expect(overlay()).not.toBeNull(), {interval: 5})
    await findTile('a')
    await waitFor(() => expect(overlay()).toBeNull())
    for (const id of ids) {
      expect(document.querySelector<HTMLElement>(`[data-photo="${id}"] img`)!.style.visibility).toBe('')
    }
  })

  /** A cell whose image never loaded stays out of the effect and its photo stays visible. */
  it('unpacks the ready cells without waiting for a pending one', async () => {
    album(['a', 'held-b'])
    await open()
    await waitFor(() => expect(overlay()).not.toBeNull(), {interval: 5})
    expect(document.querySelector<HTMLElement>('[data-photo="held-b"] img')?.style.visibility || '').toBe('')
    await waitFor(() => expect(overlay()).toBeNull())
  })

  /** A destination that arrives after 120 ms appears without the effect. */
  it('skips the effect when the photos arrive after the deadline', async () => {
    album(ids, 300)
    await open()
    await findTile('a')
    await new Promise(resolve => setTimeout(resolve, 100))
    expect(overlay()).toBeNull()
  })

  /** Animations off is the default and never draws the overlay. */
  it('cuts to the photos when Animations is off', async () => {
    localStorage.removeItem('gallery-single-view')
    album(ids)
    await open()
    await findTile('a')
    await new Promise(resolve => setTimeout(resolve, 100))
    expect(overlay()).toBeNull()
  })

  /** A photo grows into the viewer and shrinks back into its tile, twenty times without leftovers. */
  it('opens and closes the viewer with the photo', async () => {
    album(['a', 'b'])
    renderGallery('/photos?q=tag%3Atrip')
    await findTile('a')
    await waitFor(() => expect(document.querySelector<HTMLImageElement>('[data-photo="a"] img')!.naturalWidth).toBeGreaterThan(0))
    let drawn = 0
    const observer = new MutationObserver(() => { if (overlay()) drawn++ })
    observer.observe(document.body, {childList: true})
    for (let index = 0; index < 20; index++) {
      await userEvent.click(await findTile('a'))
      await screen.findByRole('img', {name: /Trips|Media image|photo/})
      await waitFor(() => expect(overlay()).toBeNull())
      await userEvent.keyboard('{Escape}')
      await findTile('a')
      await waitFor(() => expect(overlay()).toBeNull())
    }
    observer.disconnect()
    expect(drawn).toBe(40)
    expect(document.querySelector<HTMLElement>('[data-photo="a"] img')!.style.visibility).toBe('')
  }, 30_000)
})
