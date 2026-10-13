/** Responsive tools preserve photo space, focus, query context, and visible position. */
import { act, fireEvent, screen, waitFor } from '@testing-library/react'
import { afterEach, describe, expect, it } from 'vitest'
import { page, userEvent } from 'vitest/browser'
import { http, HttpResponse } from 'msw'
import { renderGallery, menuAction } from './test/gallery'
import { imageEntry, item, searchPage } from './test/fixtures'
import { worker } from './test/server'

afterEach(async () => { await page.viewport(1000, 700) })

function seed(count = 2) {
  window.__homeGallery = {disabled: ['serverEvents'], searchQuery: '', searchPage:
    searchPage(Array.from({length: count}, (_, index) => item({id: `photo-${index}`})))}
}

describe('responsive screens', () => {
  it('keeps desktop input focus while opening suggestions and reflows beside one 400px panel', async () => {
    await page.viewport(1200, 800)
    seed(30)
    renderGallery()
    const input = screen.getByRole('textbox', {name: 'Search photos, tags, places'})
    await userEvent.click(input)
    expect(document.activeElement).toBe(input)
    const panel = screen.getByRole('complementary', {name: 'Search panel'})
    expect(panel.getBoundingClientRect().width).toBe(400)
    expect(document.querySelector('.gallery-bar')!.getBoundingClientRect().height).toBe(56)
    expect(document.querySelector('.stream')!.getBoundingClientRect().width).toBe(800)
    expect(screen.getAllByRole('textbox')).toHaveLength(1)
    await menuAction('Select photos')
    expect(screen.queryByRole('complementary', {name: 'Search panel'})).toBeNull()
    expect(screen.queryByRole('complementary')).toBeNull()
    expect(screen.getByText('0 selected')).toBeTruthy()
  })

  it('keeps phone viewer tools above the photo and supports sheet drag and keyboard-size viewports', async () => {
    await page.viewport(390, 844)
    seed()
    renderGallery('/view/photo-0')
    await screen.findByRole('img', {name: 'Trips/Summer image.jpg'})
    const height = document.querySelector('.viewer')!.getBoundingClientRect().height
    expect(document.querySelector('.gallery-bar')!.getBoundingClientRect().top).toBe(0)
    expect(document.querySelector('.status-strip')).toBeNull()
    await menuAction('Edit tags')
    const panel = screen.getByRole('complementary', {name: 'Edit tags panel'})
    await waitFor(() => expect(Math.round(panel.getBoundingClientRect().height)).toBe(422))
    expect(document.querySelector('.viewer')!.getBoundingClientRect().height).toBe(height)
    await userEvent.dragAndDrop(screen.getByRole('button', {name: 'Expand panel'}),
      screen.getByRole('button', {name: /Back/}))
    await waitFor(() => expect(panel.getBoundingClientRect().height).toBeGreaterThan(700))
    await userEvent.click(screen.getByRole('combobox', {name: 'Add tag'}))
    await page.viewport(390, 430)
    for (const name of ['Add', 'Done']) {
      const box = screen.getByRole('button', {name}).getBoundingClientRect()
      expect(box.top).toBeGreaterThanOrEqual(56)
      expect(box.bottom).toBeLessThanOrEqual(430)
    }
    await userEvent.click(screen.getByRole('button', {name: 'Done'}))
    await userEvent.click(screen.getByRole('button', {name: /^Search$/}))
    expect(document.activeElement).toBe(screen.getByRole('textbox', {name: 'Search photos, tags, places'}))
  })

  it('returns to the viewed row and its query after browsing a photo', async () => {
    seed(100)
    window.__homeGallery!.searchQuery = 'tag:summer'
    renderGallery('/search/tag%3Asummer')
    const scroll = screen.getByLabelText('Photo stream')
    act(() => { scroll.scrollTop = 1600; fireEvent.scroll(scroll) })
    const tile = await screen.findByRole('button', {name: /Open .* photo-20$/})
    await userEvent.click(tile)
    await screen.findByRole('img', {name: 'Trips/Summer image.jpg'})
    await userEvent.click(screen.getByRole('button', {name: /Back/}))
    await waitFor(() => expect(screen.getByLabelText('Current URL').textContent).toBe('/search/tag%3Asummer'))
    await waitFor(() => expect(screen.getByLabelText('Photo stream').scrollTop).toBeGreaterThan(0))
    const restored = screen.getByRole('button', {name: /Open .* photo-20$/}).getBoundingClientRect()
    const viewport = screen.getByLabelText('Photo stream').getBoundingClientRect()
    expect(restored.top).toBeGreaterThanOrEqual(viewport.top)
    expect(restored.bottom).toBeLessThanOrEqual(viewport.bottom)
  })

  it('opens the standalone map from Menu and respects the map flag', async () => {
    seed()
    const first = renderGallery('/search/tag%3Asummer')
    await menuAction('Open map')
    await waitFor(() => expect(screen.getByLabelText('Current URL').textContent).toBe('/map?q=tag%3Asummer'))
    await menuAction('View photos')
    await waitFor(() => expect(screen.getByLabelText('Current URL').textContent).toBe('/search/tag%3Asummer'))
    first.unmount()
    seed()
    window.__homeGallery!.pages = {disabled: ['map']}
    renderGallery('/years')
    await screen.findByRole('button', {name: '2024'})
    expect(screen.queryByRole('button', {name: 'Open map'})).toBeNull()
  })

  it('renders Menu after a fileless entry arrives', async () => {
    seed()
    worker.use(http.get('*/api/entry/:id', () =>
      HttpResponse.json(imageEntry({id: 'photo-0', files: undefined, description: 'Fileless entry loaded'}))))
    renderGallery('/view/photo-0')
    await menuAction('Show details')
    await screen.findByText('Fileless entry loaded')
    await userEvent.click(screen.getByRole('button', {name: /^Menu$/}))
    expect(screen.getByRole('button', {name: 'Copy link'})).toBeTruthy()
    expect(screen.queryByRole('link', {name: /Download original/})).toBeNull()
    expect(screen.queryByRole('alert')).toBeNull()
  })

  it.each([1, '00:00:01.000000000'])('renders video Details for stored duration %s', async duration => {
    seed()
    worker.use(http.get('*/api/entry/:id', () => HttpResponse.json(imageEntry({
      id: 'photo-0', type: 'video', duration, previews: ['video-preview-720.mp4'],
    }))))
    renderGallery('/view/photo-0')
    await menuAction('Show details')
    expect(await screen.findByText('Duration 00:01')).toBeTruthy()
  })

  it('restarts idle fade when a playing video changes to a photo', async () => {
    seed()
    worker.use(http.get('*/api/entry/:id', ({params}) => HttpResponse.json(imageEntry({
      id: String(params.id), type: params.id === 'photo-0' ? 'video' : 'image',
      previews: params.id === 'photo-0' ? ['video-preview-720.mp4'] : item().previews,
    }))))
    renderGallery('/view/photo-0')
    await waitFor(() => expect(document.querySelector('video')).toBeTruthy())
    act(() => fireEvent.play(document.querySelector('video')!))
    expect(screen.queryByRole('button', {name: /^Menu$/})).toBeNull()
    await userEvent.keyboard('{ArrowRight}')
    await screen.findByRole('img', {name: 'Trips/Summer image.jpg'})
    await waitFor(() => expect(screen.getByRole('button', {name: /^Menu$/})).toBeTruthy())
    await waitFor(() => expect(screen.queryByRole('button', {name: /^Menu$/})).toBeNull(), {timeout: 3000})
  })

  it('fades idle viewer chrome, removes its focus targets, and restores it by keyboard', async () => {
    seed()
    renderGallery('/view/photo-0')
    await screen.findByRole('img', {name: 'Trips/Summer image.jpg'})
    await userEvent.click(screen.getByRole('button', {name: 'Next photo'}))
    await waitFor(() => expect(screen.getByLabelText('Current URL').textContent).toBe('/view/photo-1'))
    await waitFor(() => expect(screen.queryByRole('button', {name: /^Menu$/})).toBeNull(), {timeout: 3000})
    await userEvent.keyboard('/')
    await waitFor(() => expect(document.activeElement).toBe(
      screen.getByRole('textbox', {name: 'Search photos, tags, places'})))
    await userEvent.click(screen.getByRole('button', {name: 'Close Search'}))
    await waitFor(() => expect(screen.getByRole('button', {name: /^Menu$/})).toBeTruthy())
    await userEvent.click(screen.getByRole('button', {name: /^Menu$/}))
    await new Promise(resolve => setTimeout(resolve, 2100))
    expect(screen.getByRole('button', {name: 'Copy link'})).toBeTruthy()
  })

  it('shows the actual visible date on scroll, hides after rest, and jumps to a server month offset', async () => {
    await page.viewport(1000, 700)
    seed(100)
    window.__homeGallery!.searchPage!.months = [{month: '2024-06', offset: 0}, {month: '2023-01', offset: 23}]
    const offsets: string[] = []
    worker.use(http.get('*/api/search.json', ({request}) => {
      offsets.push(new URL(request.url).searchParams.get('offset')!)
      return HttpResponse.json(searchPage([item()], 23, 100))
    }))
    renderGallery()
    const scroll = screen.getByLabelText('Photo stream')
    act(() => { scroll.scrollTop = 700; fireEvent.scroll(scroll) })
    await waitFor(() => expect(screen.getByRole('button', {name: /Browse dates/})
      .getAttribute('aria-label')).not.toContain(' 1 of '))
    await waitFor(() => expect(document.querySelector('.scrubber')!.classList.contains('active')).toBe(false),
      {timeout: 1800})
    act(() => fireEvent.scroll(scroll))
    await userEvent.click(screen.getByRole('button', {name: /Browse dates/}))
    await userEvent.click(screen.getByRole('button', {name: '2023-01'}))
    await waitFor(() => expect(offsets).toContain('23'))
  })

  it('uses position for unordered results and shows a named context with its seed thumbnail', async () => {
    seed()
    window.__homeGallery!.searchQuery = 'similar:seed'
    delete window.__homeGallery!.searchPage!.months
    renderGallery('/similar/seed')
    expect(await screen.findByRole('img', {name: 'Search reference'})).toBeTruthy()
    expect(screen.getByText('Similar to seed')).toBeTruthy()
    expect(screen.getByRole('button', {name: /Browse dates/}).textContent).toBe('1 / 2')
    await userEvent.click(screen.getByRole('button', {name: 'Clear search'}))
    await waitFor(() => expect(screen.getByLabelText('Current URL').textContent).toBe('/'))
  })
})
