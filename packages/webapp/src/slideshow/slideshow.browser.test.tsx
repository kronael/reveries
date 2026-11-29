/** The slideshow shows each search item for its play seconds, pages ahead, loops and keeps its bar. */
import { act, screen, waitFor } from '@testing-library/react'
import { http, HttpResponse } from 'msw'
import { afterEach, describe, expect, it, vi } from 'vitest'
import { userEvent } from 'vitest/browser'
import type { Item } from '../api/models'
import { imageEntry, item, searchPage } from '../test/fixtures'
import { renderGallery } from '../test/gallery'
import { worker } from '../test/server'
import { watchOverlays } from '../test/webgl'

const slide = () => screen.getByRole('main', {name: 'Slideshow'}).querySelector('img')?.alt.split(' ').at(-1)

function play(items: Item[], total = items.length) {
  window.__homeGallery = {disabled: ['serverEvents'], searchQuery: 'tag:summer',
    searchPage: {...searchPage(items, 0, total), slideshow: true}}
  return renderGallery('/play?q=tag%3Asummer')
}

describe('slideshow', () => {
  afterEach(() => { vi.useRealTimers() })

  it('shows each item for its play seconds and keeps the bar', async () => {
    vi.useFakeTimers({toFake: ['setTimeout', 'clearTimeout']})
    play(['one', 'two', 'three'].map((id, index) =>
      item({id, play: [1, 10, 4][index], previews: [`${id}-image-preview-1024.jpg`]})))
    const presented = async (id: string) => {
      const image = screen.getByRole('main', {name: 'Slideshow'}).querySelector('img')!
      if (!image.complete) await new Promise(resolve => image.addEventListener('load', resolve, {once: true}))
      await act(async () => {})
      expect(slide()).toBe(id)
    }
    await presented('one')
    act(() => vi.advanceTimersByTime(999))
    expect(slide()).toBe('one')
    act(() => vi.advanceTimersByTime(1))
    await presented('two')
    act(() => vi.advanceTimersByTime(9999))
    expect(slide()).toBe('two')
    act(() => vi.advanceTimersByTime(1))
    await presented('three')
    expect(screen.getByRole('button', {name: 'Home'})).toBeTruthy()
  })

  it('keeps the controls in the bar with no Actions menu and shows the position', async () => {
    play(['one', 'two', 'three'].map(id => item({id, play: 10})))
    expect(screen.queryByRole('button', {name: 'Actions'})).toBeNull()
    expect(screen.getByRole('button', {name: 'Pause'})).toBeTruthy()
    expect(screen.getByText(/1 Jun 2024 · 1 of 3$/)).toBeTruthy()
    await userEvent.click(screen.getByRole('button', {name: 'Next'}))
    expect(screen.getByText(/ · 2 of 3$/)).toBeTruthy()
  })

  it('titles a show started from a search by its query', async () => {
    window.__homeGallery = {disabled: ['serverEvents'], searchQuery: 'tag:summer',
      searchPage: {...searchPage([item({id: 'one'})]), title: 'Tag summer'}}
    worker.use(http.get('*/api/search.json', () =>
      HttpResponse.json({...searchPage([item({id: 'one'})]), title: 'Tag summer', slideshow: true})))
    renderGallery('/photos?q=tag%3Asummer')
    await userEvent.click(screen.getByRole('button', {name: 'Play slideshow'}))
    expect(await screen.findByRole('main', {name: 'Slideshow'})).toBeTruthy()
    await waitFor(() => expect(document.querySelector('.page-title')!.textContent).toBe('Tag summer'))
  })

  it('offers no Play for an empty search', async () => {
    window.__homeGallery = {disabled: ['serverEvents'], searchQuery: 'nomatch', searchPage: searchPage([])}
    renderGallery('/search/nomatch')
    expect(await screen.findByRole('status')).toBeTruthy()
    expect(screen.queryByRole('button', {name: 'Play slideshow'})).toBeNull()
  })

  it('disables Pause when a direct link plays an empty list', async () => {
    window.__homeGallery = {disabled: ['serverEvents'], searchQuery: 'nomatch',
      searchPage: {...searchPage([]), slideshow: true}}
    renderGallery('/play?q=nomatch')
    expect(await screen.findByText('No photos to play')).toBeTruthy()
    expect((screen.getByRole('button', {name: 'Pause'}) as HTMLButtonElement).disabled).toBe(true)
  })

  it('loads the next page when three items remain and waits for it at the page end', async () => {
    const offsets: string[] = []
    let release = () => {}
    const loaded = new Promise<void>(resolve => { release = resolve })
    worker.use(http.get('*/api/search.json', async ({request}) => {
      offsets.push(new URL(request.url).searchParams.get('offset')!)
      await loaded
      return HttpResponse.json(searchPage([item({id: 'six', play: 10})], 5, 6))
    }))
    play(['one', 'two', 'three', 'four', 'five'].map(id => item({id, play: 10})), 6)
    await new Promise(resolve => setTimeout(resolve, 200))
    expect(offsets).toEqual([])
    await userEvent.keyboard('{ArrowRight}')
    expect(slide()).toBe('two')
    await waitFor(() => expect(offsets).toEqual(['5']))
    await userEvent.keyboard('{ArrowRight}{ArrowRight}{ArrowRight}{ArrowRight}')
    expect(slide()).toBe('five')
    expect(offsets).toEqual(['5'])
    release()
    await new Promise(resolve => setTimeout(resolve, 200))
    await userEvent.keyboard('{ArrowRight}')
    expect(slide()).toBe('six')
    expect(offsets).toEqual(['5'])
  })

  it('wraps from the last item to the first with a fresh first page', async () => {
    const offsets: string[] = []
    worker.use(http.get('*/api/search.json', ({request}) => {
      offsets.push(new URL(request.url).searchParams.get('offset')!)
      return HttpResponse.json(searchPage([item({id: 'one', play: 10}), item({id: 'two', play: 10})]))
    }))
    play([item({id: 'one', play: 10}), item({id: 'two', play: 10})])
    await userEvent.click(screen.getByRole('button', {name: 'Next'}))
    expect(slide()).toBe('two')
    await userEvent.click(screen.getByRole('button', {name: 'Next'}))
    await waitFor(() => expect(offsets).toEqual(['0']))
    expect(slide()).toBe('one')
  })

  it('captions the slide from the entry and drops the caption without a description', async () => {
    worker.use(http.get('*/api/entry/:id', ({params}) => HttpResponse.json(imageEntry(params.id === 'one'
      ? {id: 'one', description: 'Harbour at dusk', city: 'Lisbon', country: 'Portugal', make: 'Canon', model: 'EOS R'}
      : {id: String(params.id), city: 'Porto', make: 'unknown'}))))
    play([item({id: 'one', play: 10}), item({id: 'two', play: 10})])
    expect((await screen.findByText('Harbour at dusk')).className).toBe('caption')
    expect(screen.getByText('1 Jun 2024 · Lisbon · Portugal · Canon EOS R · 1 of 2')).toBeTruthy()
    await userEvent.keyboard('{ArrowRight}')
    expect(await screen.findByText('1 Jun 2024 · Porto · 2 of 2')).toBeTruthy()
    expect(document.querySelector('.caption')).toBeNull()
  })

  it('shows the poster of a video', async () => {
    play([item({id: 'clip', type: 'video', previews: ['clip-video-preview-720.mp4', 'clip-image-preview-1920.jpg']})])
    expect(screen.getByRole('main', {name: 'Slideshow'}).querySelector('img')!.src).toContain('clip-image-preview-1920.jpg')
    expect(document.querySelector('video')).toBeNull()
  })

  it('pauses, steps and leaves by keyboard and opens the viewer', async () => {
    play([item({id: 'one', play: 2}), item({id: 'two', play: 2})])
    await userEvent.keyboard(' ')
    await new Promise(resolve => setTimeout(resolve, 2200))
    expect(slide()).toBe('one')
    await userEvent.keyboard('{ArrowRight}')
    expect(slide()).toBe('two')
    await userEvent.keyboard('{ArrowLeft}{ArrowLeft}')
    expect(slide()).toBe('one')
    await userEvent.click(screen.getByRole('button', {name: 'Play'}))
    await userEvent.click(screen.getByRole('button', {name: 'Pause'}))
    await userEvent.click(screen.getByRole('button', {name: 'Open'}))
    await waitFor(() => expect(screen.getByLabelText('Current URL').textContent).toBe('/view/one?q=tag%3Asummer'))
  })

  it('resumes at the last photo viewed after opening the viewer and stepping', async () => {
    const photos = ['one', 'two', 'three'].map(id => item({id, play: 10}))
    let reads = 0
    worker.use(http.get('*/api/search.json', () => { reads++; return HttpResponse.json(searchPage(photos)) }))
    play(photos)
    await userEvent.click(screen.getByRole('button', {name: 'Open'}))
    await screen.findByRole('img', {name: 'Trips/Summer image.jpg'})
    ;(document.activeElement as HTMLElement)?.blur()
    await userEvent.keyboard('{ArrowRight}')
    await waitFor(() => expect(screen.getByLabelText('Current URL').textContent).toBe('/view/two?q=tag%3Asummer'))
    await userEvent.keyboard('{Escape}')
    await waitFor(() => expect(reads).toBeGreaterThanOrEqual(3))
    await new Promise(resolve => setTimeout(resolve, 100))
    expect(slide()).toBe('two')
  })

  it('stays paused after Open and Escape, and keeps playing when it was playing', async () => {
    const photos = ['one', 'two', 'three'].map(id => item({id, play: 1}))
    worker.use(http.get('*/api/search.json', () => HttpResponse.json(searchPage(photos))))
    play(photos)
    await userEvent.click(screen.getByRole('button', {name: 'Pause'}))
    await userEvent.click(screen.getByRole('button', {name: 'Next'}))
    await userEvent.click(screen.getByRole('button', {name: 'Open'}))
    await screen.findByRole('img', {name: 'Trips/Summer image.jpg'})
    await userEvent.keyboard('{Escape}')
    expect(await screen.findByRole('button', {name: 'Play'})).toBeTruthy()
    await waitFor(() => expect(slide()).toBe('two'))
    await new Promise(resolve => setTimeout(resolve, 1300))
    expect(slide()).toBe('two')
    await userEvent.click(screen.getByRole('button', {name: 'Play'}))
    await userEvent.click(screen.getByRole('button', {name: 'Open'}))
    await screen.findByRole('img', {name: 'Trips/Summer image.jpg'})
    await userEvent.keyboard('{Escape}')
    expect(await screen.findByRole('button', {name: 'Pause'})).toBeTruthy()
    await waitFor(() => expect(slide()).toBe('two'))
  })

  it('keeps its keys while a button has focus and leaves on Escape', async () => {
    play(['one', 'two', 'three'].map(id => item({id, play: 10})))
    await userEvent.click(screen.getByRole('button', {name: 'Next'}))
    expect(slide()).toBe('two')
    await userEvent.keyboard('{ArrowRight}')
    expect(slide()).toBe('three')
    await userEvent.click(screen.getByRole('button', {name: 'Pause'}))
    await userEvent.keyboard(' ')
    expect(screen.getByRole('button', {name: 'Pause'})).toBeTruthy()
    await userEvent.keyboard('{Escape}')
    await waitFor(() => expect(screen.getByLabelText('Current URL').textContent).toBe('/'))
  })

  it('returns on Escape', async () => {
    play([item({id: 'one', play: 10})])
    await userEvent.keyboard('{Escape}')
    await waitFor(() => expect(screen.getByLabelText('Current URL').textContent).toBe('/'))
  })

  /** Play asks for slideshow pages and never reuses an ordinary page for the same query. */
  it('requests slideshow pages for a direct link with an ordinary bootstrap page', async () => {
    const requests: URLSearchParams[] = []
    worker.use(http.get('*/api/search.json', ({request}) => {
      requests.push(new URL(request.url).searchParams)
      return HttpResponse.json({...searchPage([item({id: 'one'}), item({id: 'two'})]), slideshow: true})
    }))
    window.__homeGallery = {disabled: ['serverEvents'], searchQuery: 'tag:summer', searchPage: searchPage([item({id: 'old'})])}
    renderGallery('/play?q=tag%3Asummer')
    await waitFor(() => expect(slide()).toBe('one'))
    expect(requests.filter(params => params.get('q') === 'tag:summer').map(params => params.get('slideshow')))
      .toEqual(['1'])
  })

  /** With Animations on, Next keeps the outgoing photo until the incoming one loads, then plays the server plan. */
  it('plays the planned wipe and then shows one photo', async () => {
    localStorage.setItem('gallery-single-view', JSON.stringify({state: {reduceMotion: false}}))
    const photos = [item({id: 'one', previews: ['one-image-preview-1024.jpg'], play: 10}),
      item({id: 'two', previews: ['two-image-preview-1024.jpg'], play: 10, transition: {from: 'one', id: 'wipe', ms: 300, seed: 1, amount: 0.5, direction: 1}})]
    play(photos)
    const main = screen.getByRole('main', {name: 'Slideshow'})
    await waitFor(() => expect(main.querySelector('img')!.naturalWidth).toBeGreaterThan(0))
    const overlays = watchOverlays()
    await userEvent.click(screen.getByRole('button', {name: 'Next'}))
    await waitFor(() => expect(overlays.count).toBe(1), {timeout: 5000})
    overlays.stop()
    expect(slide()).toBe('two')
    await waitFor(() => expect(document.querySelector('canvas[aria-hidden]')).toBeNull())
    await waitFor(() => expect(main.querySelectorAll('img')).toHaveLength(1))
    expect(main.querySelector('img')!.style.visibility).toBe('')
  })

  /** Previous does not match the incoming plan, so the photos crossfade in the DOM. */
  it('crossfades when the plan names another predecessor', async () => {
    localStorage.setItem('gallery-single-view', JSON.stringify({state: {reduceMotion: false}}))
    const wipe = {from: 'one', id: 'wipe', ms: 300, seed: 1, amount: 0.5, direction: 1}
    play([item({id: 'one', previews: ['one-image-preview-1024.jpg'], play: 10, transition: wipe}), item({id: 'two', previews: ['two-image-preview-1024.jpg'], play: 10, transition: wipe})])
    const main = screen.getByRole('main', {name: 'Slideshow'})
    await userEvent.click(screen.getByRole('button', {name: 'Next'}))
    await waitFor(() => expect(main.querySelectorAll('img')).toHaveLength(1))
    await userEvent.click(screen.getByRole('button', {name: 'Previous'}))
    await waitFor(() => expect(main.querySelector('img.leaving')?.getAnimations()).toHaveLength(1), {interval: 5})
    expect(document.querySelector('canvas[aria-hidden]')).toBeNull()
    await waitFor(() => expect(main.querySelectorAll('img')).toHaveLength(1))
  })

  /** Animations off cuts to the incoming photo. */
  it('cuts when Animations is off', async () => {
    localStorage.removeItem('gallery-single-view')
    play([item({id: 'one', previews: ['one-image-preview-1024.jpg'], play: 10}), item({id: 'two', previews: ['two-image-preview-1024.jpg'], play: 10})])
    const main = screen.getByRole('main', {name: 'Slideshow'})
    await waitFor(() => expect(main.querySelector('img')!.naturalWidth).toBeGreaterThan(0))
    await userEvent.click(screen.getByRole('button', {name: 'Next'}))
    await waitFor(() => expect(main.querySelectorAll('img')).toHaveLength(1))
    expect(main.querySelector('img.leaving')).toBeNull()
  })
})

