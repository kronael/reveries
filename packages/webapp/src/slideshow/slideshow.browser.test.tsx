/** The slideshow shows each search item for its play seconds, pages ahead, loops and keeps its bar. */
import { act, fireEvent, screen, waitFor } from '@testing-library/react'
import { http, HttpResponse } from 'msw'
import { afterEach, describe, expect, it, vi } from 'vitest'
import { page, userEvent } from 'vitest/browser'
import type { Item } from '../api/models'
import { imageEntry, item, searchPage } from '../test/fixtures'
import { renderGallery } from '../test/gallery'
import { worker } from '../test/server'
import { watchOverlays } from '../test/webgl'

const slide = () => screen.getByRole('main', {name: 'Slideshow'}).querySelector('img')?.dataset.id

function play(items: Item[], total = items.length) {
  window.__homeGallery = {searchQuery: 'tag:summer',
    searchPage: {...searchPage(items, 0, total), slideshow: true}}
  return renderGallery('/play?q=tag%3Asummer')
}

describe('slideshow', () => {
  afterEach(async () => { vi.useRealTimers(); vi.restoreAllMocks(); await page.viewport(1000, 700) })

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
    expect(screen.getByRole('button', {name: 'Photos'})).toBeTruthy()
  })

  it('keeps the controls in the bar with no Actions menu and shows the position', async () => {
    play(['one', 'two', 'three'].map(id => item({id, play: 10})))
    expect(screen.queryByRole('button', {name: 'Actions'})).toBeNull()
    expect(screen.getByRole('button', {name: 'Pause'})).toBeTruthy()
    expect(screen.getByText(/1 June 2024 · 1 of 3$/)).toBeTruthy()
    await userEvent.click(screen.getByRole('button', {name: 'Next'}))
    expect(screen.getByText(/ · 2 of 3$/)).toBeTruthy()
  })

  /** A phone bar shows its title whole or not at all, never clipped to a sliver. */
  it('shows the title whole or not at all at 390 px', async () => {
    await page.viewport(390, 844)
    window.__homeGallery = {searchQuery: '',
      searchPage: {...searchPage(['one', 'two'].map(id => item({id, play: 10}))), title: 'All photos', slideshow: true}}
    renderGallery('/play?q=')
    await screen.findByRole('button', {name: 'Pause'})
    const title = document.querySelector<HTMLElement>('.page-title')!
    expect(title.offsetWidth === 0 || title.scrollWidth <= title.clientWidth).toBe(true)
  })

  /** Every slideshow control fits a 320 px bar side by side. */
  it('fits all slideshow controls at 320 px', async () => {
    await page.viewport(320, 640)
    play(['one', 'two'].map(id => item({id, play: 10})))
    await screen.findByRole('button', {name: 'Pause'})
    const boxes = Array.from(document.querySelectorAll('.gallery-bar button')).map(button => button.getBoundingClientRect())
    expect(boxes.map(box => box.width >= 44)).toEqual(boxes.map(() => true))
    for (const [index, box] of boxes.entries()) {
      expect(box.left).toBeGreaterThanOrEqual(index ? boxes[index - 1].right : 0)
      expect(box.right).toBeLessThanOrEqual(320)
    }
  })

  it('titles a show started from a search by its query', async () => {
    window.__homeGallery = {searchQuery: 'tag:summer',
      searchPage: {...searchPage([item({id: 'one'})]), title: 'Tag summer'}}
    worker.use(http.get('*/api/search.json', () =>
      HttpResponse.json({...searchPage([item({id: 'one'})]), title: 'Tag summer', slideshow: true})))
    renderGallery('/photos?q=tag%3Asummer')
    await userEvent.click(screen.getByRole('button', {name: 'Play slideshow'}))
    expect(await screen.findByRole('main', {name: 'Slideshow'})).toBeTruthy()
    await waitFor(() => expect(document.querySelector('.page-title')!.textContent).toBe('Tag summer'))
  })

  it('offers no Play for an empty search', async () => {
    window.__homeGallery = {searchQuery: 'nomatch', searchPage: searchPage([])}
    renderGallery('/search/nomatch')
    expect(await screen.findByRole('status')).toBeTruthy()
    expect(screen.queryByRole('button', {name: 'Play slideshow'})).toBeNull()
  })

  it('disables Pause when a direct link plays an empty list', async () => {
    window.__homeGallery = {searchQuery: 'nomatch',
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

  it('captions the slide from the entry and drops the caption that a camera wrote', async () => {
    worker.use(http.get('*/api/entry/:id', ({params}) => HttpResponse.json(imageEntry(params.id === 'one'
      ? {id: 'one', description: 'Harbour at dusk', city: 'Lisbon', country: 'Portugal', make: 'Canon', model: 'EOS R'}
      : {id: String(params.id), description: 'OLYMPUS DIGITAL CAMERA', city: 'Porto', make: 'unknown'}))))
    play([item({id: 'one', play: 10}), item({id: 'two', play: 10})])
    expect((await screen.findByText('Harbour at dusk')).className).toBe('caption')
    expect(screen.getByText('1 June 2024 · Lisbon · Portugal · 1 of 2')).toBeTruthy()
    await userEvent.keyboard('{ArrowRight}')
    expect(await screen.findByText('1 June 2024 · Porto · 2 of 2')).toBeTruthy()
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
    // A linked show returns to its list, as the viewer does.
    await waitFor(() => expect(screen.getByLabelText('Current URL').textContent).toBe('/photos?q=tag%3Asummer'))
  })

  it('returns on Escape', async () => {
    play([item({id: 'one', play: 10})])
    await userEvent.keyboard('{Escape}')
    // A linked show returns to its list, as the viewer does.
    await waitFor(() => expect(screen.getByLabelText('Current URL').textContent).toBe('/photos?q=tag%3Asummer'))
  })

  /** Play asks for slideshow pages and never reuses an ordinary page for the same query. */
  it('requests slideshow pages for a direct link with an ordinary bootstrap page', async () => {
    const requests: URLSearchParams[] = []
    worker.use(http.get('*/api/search.json', ({request}) => {
      requests.push(new URL(request.url).searchParams)
      return HttpResponse.json({...searchPage([item({id: 'one'}), item({id: 'two'})]), slideshow: true})
    }))
    window.__homeGallery = {searchQuery: 'tag:summer', searchPage: searchPage([item({id: 'old'})])}
    renderGallery('/play?q=tag%3Asummer')
    await waitFor(() => expect(slide()).toBe('one'))
    expect(requests.filter(params => params.get('q') === 'tag:summer').map(params => params.get('slideshow')))
      .toEqual(['1'])
  })

  /** With Animations on, Next keeps the outgoing photo until the incoming one loads, then plays the server plan. */
  it('plays the planned wipe and then shows one photo', async () => {
    localStorage.setItem('gallery-single-view', JSON.stringify({state: {reduceMotion: false}}))
    const photos = [item({id: 'one', previews: ['one-image-preview-1024.jpg'], play: 10}),
      item({id: 'two', previews: ['two-image-preview-1024.jpg'], play: 10,
        transition: {from: 'one', id: 'wipe', ms: 300, seed: 1, amount: 0.5, direction: 1}})]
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
    play([item({id: 'one', previews: ['one-image-preview-1024.jpg'], play: 10, transition: wipe}),
      item({id: 'two', previews: ['two-image-preview-1024.jpg'], play: 10, transition: wipe})])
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
    play([item({id: 'one', previews: ['one-image-preview-1024.jpg'], play: 10}),
      item({id: 'two', previews: ['two-image-preview-1024.jpg'], play: 10})])
    const main = screen.getByRole('main', {name: 'Slideshow'})
    await waitFor(() => expect(main.querySelector('img')!.naturalWidth).toBeGreaterThan(0))
    await userEvent.click(screen.getByRole('button', {name: 'Next'}))
    await waitFor(() => expect(main.querySelectorAll('img')).toHaveLength(1))
    expect(main.querySelector('img.leaving')).toBeNull()
  })

  /** Dwell motion freezes for Pause, preserves its frame on Next, and releases animations on exit. */
  it('preserves motion through pause and the outgoing handoff', async () => {
    localStorage.setItem('gallery-single-view', JSON.stringify({state: {reduceMotion: false}}))
    const transition = {from: 'one', id: 'fade', ms: 600, seed: 1, amount: 0.5, direction: 1}
    const view = play(['one', 'two'].map(id => item({id, play: 10,
      previews: [`${id}-image-preview-1024.jpg`], transition})))
    const main = screen.getByRole('main', {name: 'Slideshow'})
    await waitFor(() => expect(main.querySelector('img')!.getAnimations()).toHaveLength(1))
    const animation = main.querySelector('img')!.getAnimations()[0]
    await userEvent.click(screen.getByRole('button', {name: 'Pause'}))
    expect(animation.playState).toBe('paused')
    animation.currentTime = 5000
    const before = main.querySelector('img')!.getBoundingClientRect()
    await userEvent.click(screen.getByRole('button', {name: 'Next'}))
    const after = main.querySelector('img.leaving')!.getBoundingClientRect()
    expect(after.x).toBeCloseTo(before.x)
    expect(after.y).toBeCloseTo(before.y)
    expect(after.width).toBeCloseTo(before.width)
    expect(after.height).toBeCloseTo(before.height)
    await waitFor(() => expect(main.querySelectorAll('img')).toHaveLength(1))
    await waitFor(() => expect(main.querySelector('img')!.getAnimations()).toHaveLength(1))
    const nextMotion = main.querySelector('img')!.getAnimations()[0]
    expect(nextMotion.playState).toBe('paused')
    await userEvent.click(screen.getByRole('button', {name: 'Play'}))
    expect(nextMotion.playState).toBe('running')
    view.unmount()
    expect(nextMotion.playState).toBe('idle')
    expect(document.querySelector('canvas[aria-hidden]')).toBeNull()
  })

  /** Each loop through a one-photo result gets a full dwell and retains only one image. */
  it('waits a full dwell before reloading a single-photo show', async () => {
    const photos = [item({id: 'one', play: 1})]
    const reads: number[] = []
    worker.use(http.get('*/api/search.json', () => {
      reads.push(performance.now())
      return HttpResponse.json({...searchPage(photos), slideshow: true})
    }))
    play(photos)
    const main = screen.getByRole('main', {name: 'Slideshow'})
    await waitFor(() => expect(main.querySelector('img')!.naturalWidth).toBeGreaterThan(0))
    await waitFor(() => expect(reads.length).toBeGreaterThanOrEqual(2), {timeout: 5000})
    expect(reads[1] - reads[0]).toBeGreaterThanOrEqual(900)
    expect(main.querySelectorAll('img')).toHaveLength(1)
  })

  /** Pause retains elapsed dwell time and creates only one replacement timer on resume. */
  it('resumes the remaining dwell after Pause', async () => {
    vi.useFakeTimers({toFake: ['setTimeout', 'clearTimeout', 'performance']})
    play(['one', 'two'].map(id => item({id, play: 1, previews: []})))
    act(() => vi.advanceTimersByTime(400))
    fireEvent.click(screen.getByRole('button', {name: 'Pause'}))
    act(() => vi.advanceTimersByTime(10000))
    expect(slide()).toBe('one')
    fireEvent.click(screen.getByRole('button', {name: 'Play'}))
    act(() => vi.advanceTimersByTime(599))
    expect(slide()).toBe('one')
    act(() => vi.advanceTimersByTime(1))
    expect(slide()).toBe('two')
  })

  /** Leaving during a DOM crossfade cancels the animation before React removes its image ref. */
  it('cancels an active DOM crossfade on unmount', async () => {
    localStorage.setItem('gallery-single-view', JSON.stringify({state: {reduceMotion: false}}))
    const view = play(['one', 'two'].map(id => item({id, play: 10, previews: [`${id}-image-preview-1024.jpg`],
      transition: {from: 'one', id: 'fade', ms: 600, seed: 1, amount: 0.5, direction: 1}})))
    const main = screen.getByRole('main', {name: 'Slideshow'})
    await waitFor(() => expect(main.querySelector('img')!.naturalWidth).toBeGreaterThan(0))
    await userEvent.click(screen.getByRole('button', {name: 'Next'}))
    await waitFor(() => expect(main.querySelector('img.leaving')?.getAnimations()).toHaveLength(1))
    const animation = main.querySelector('img.leaving')!.getAnimations()[0]
    view.unmount()
    expect(animation.playState).toBe('idle')
  })

  /** A hidden document keeps its current photograph and resumes with one dwell timer. */
  it('pauses playback while the document is hidden', async () => {
    const hidden = vi.spyOn(document, 'hidden', 'get').mockReturnValue(true)
    play(['one', 'two'].map(id => item({id, play: 0.2})))
    await new Promise(resolve => setTimeout(resolve, 350))
    expect(slide()).toBe('one')
    hidden.mockReturnValue(false)
    act(() => document.dispatchEvent(new Event('visibilitychange')))
    await waitFor(() => expect(slide()).toBe('two'))
  })

  /** Reduced motion keeps both dwell and transitions still even with the saved animation preference enabled. */
  it('cuts and keeps dwell still for system reduced motion', async () => {
    localStorage.setItem('gallery-single-view', JSON.stringify({state: {reduceMotion: false}}))
    const match = window.matchMedia.bind(window)
    vi.spyOn(window, 'matchMedia').mockImplementation(query => {
      const media = match(query)
      if (query === '(prefers-reduced-motion: reduce)') Object.defineProperty(media, 'matches', {value: true})
      return media
    })
    play(['one', 'two'].map(id => item({id, play: 10, previews: [`${id}-image-preview-1024.jpg`],
      transition: {from: 'one', id: 'aperture', ms: 600, seed: 1, amount: 1, direction: 1}})))
    const main = screen.getByRole('main', {name: 'Slideshow'})
    await waitFor(() => expect(main.querySelector('img')!.naturalWidth).toBeGreaterThan(0))
    expect(main.querySelector('img')!.getAnimations()).toHaveLength(0)
    await userEvent.click(screen.getByRole('button', {name: 'Next'}))
    await waitFor(() => expect(main.querySelectorAll('img')).toHaveLength(1))
    expect(main.querySelector('img')!.getAnimations()).toHaveLength(0)
    expect(document.querySelector('canvas[aria-hidden]')).toBeNull()
  })
})

