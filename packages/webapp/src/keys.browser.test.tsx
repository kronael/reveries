import { act, screen, waitFor } from '@testing-library/react'
import { http, HttpResponse } from 'msw'
import { afterEach, describe, expect, it } from 'vitest'
import { page, userEvent } from 'vitest/browser'
import { rows } from './keys'
import { item, searchPage } from './test/fixtures'
import { findTile, renderGallery } from './test/gallery'
import { worker } from './test/server'

const url = () => screen.getByLabelText('Current URL').textContent
const press = (key: string) => act(() => { document.body.dispatchEvent(new KeyboardEvent('keydown', {key, bubbles: true})) })
const slide = () => screen.getByRole('main', {name: 'Slideshow'}).querySelector('img')?.dataset.id
const listed = () => Array.from(screen.getByRole('complementary', {name: 'Shortcuts panel'})
  .querySelectorAll('dd')).map(node => node.textContent)
const blur = () => (document.activeElement as HTMLElement | null)?.blur()
const paths = {any: '/photos?q=tag%3Asummer', list: '/photos?q=tag%3Asummer', home: '/',
  viewer: '/view/one?q=tag%3Asummer', play: '/play?q=tag%3Asummer'}
type Name = keyof typeof paths

function open(name: Name) {
  window.__homeGallery = {searchQuery: 'tag:summer', searchPage:
    {...searchPage(['one', 'two'].map(id => item({id, play: 10}))), slideshow: name === 'play'}}
  return renderGallery(paths[name])
}

const ready = {any: () => findTile('one'), list: () => findTile('one'),
  home: () => screen.findByRole('heading', {name: '2024'}),
  viewer: () => screen.findByRole('img', {name: 'Trips/Summer image.jpg'}),
  play: () => screen.findByRole('main', {name: 'Slideshow'})}

const common = ['Close', 'Show or hide shortcuts', 'Play slideshow']
const labels = {
  home: [...common, 'Search', 'Move between pictures'],
  list: ['Close, then back', ...common.slice(1), 'Move between pictures'],
  viewer: ['Close, then back to the photo, then back', 'Show or hide shortcuts', 'Play slideshow',
    'Previous photo. Ctrl goes 10 back, Ctrl+Shift 100', 'Next photo. Ctrl goes 10 on, Ctrl+Shift 100',
    'First photo', 'Last photo', 'Details', 'Similar photos', 'Show on map', 'Show photos around this time', 'Show or hide the buttons'],
  play: ['Close, then leave the slideshow', 'Show or hide shortcuts', 'Pause or play', 'Previous photo', 'Next photo'],
}

describe('keys', () => {
  afterEach(async () => { await page.viewport(1000, 700) })

  it.each([['/', '/play?q='], ['/search/beach', '/play?q=beach'],
    ['/photos?q=tag%3Asummer', '/play?q=tag%3Asummer'], ['/view/two', '/play?q=']])(
    'starts the slideshow on p from %s, which shows Play slideshow', async (path, played) => {
      window.__homeGallery = {searchQuery: '',
        searchPage: searchPage([item({id: 'one'}), item({id: 'two'})])}
      renderGallery(path)
      await screen.findByRole('button', {name: 'Play slideshow'})
      blur()
      await userEvent.keyboard('p')
      await waitFor(() => expect(url()).toBe(played))
    })

  it.each([['a one-photo viewer', '/view/one', 1], ['an empty list', '/photos?q=', 0]])(
    'does nothing on p in %s, which has no Play slideshow', async (_, path, count) => {
      const body = searchPage(Array.from({length: count}, (_, index) => item({id: ['one', 'two'][index]})))
      window.__homeGallery = {searchQuery: '', searchPage: body}
      worker.use(http.get('*/api/search.json', () => HttpResponse.json(body)))
      renderGallery(path)
      await waitFor(() => expect(document.querySelector('.viewer img, .empty-state')).toBeTruthy())
      expect(screen.queryByRole('button', {name: 'Play slideshow'})).toBeNull()
      blur()
      await userEvent.keyboard('p')
      expect(url()).toBe(path)
    })

  it('leaves Escape on a focused video to the video', async () => {
    window.__homeGallery = {searchQuery: 'tag:summer', searchPage: searchPage([
      item({id: 'one', type: 'video', seconds: 1, previews: ['video-preview-720.mp4']}), item({id: 'two'})])}
    renderGallery('/view/one?q=tag%3Asummer')
    await waitFor(() => expect(document.querySelector('video')).toBeTruthy())
    act(() => { document.querySelector('video')!.dispatchEvent(new KeyboardEvent('keydown', {key: 'Escape', bubbles: true})) })
    expect(url()).toBe('/view/one?q=tag%3Asummer')
  })

  it('types p into a text field and ignores it while selecting', async () => {
    window.__homeGallery = {searchQuery: '',
      searchPage: searchPage([item({id: 'one'}), item({id: 'two'})])}
    renderGallery('/search/beach')
    const box = await screen.findByRole('textbox') as HTMLInputElement
    await userEvent.click(box)
    await userEvent.keyboard('p')
    expect(box.value).toContain('p')
    expect(url()).toBe('/search/beach')
    await userEvent.keyboard('{Escape}')
    await userEvent.click(screen.getByRole('button', {name: 'Select photos'}))
    expect(screen.queryByRole('button', {name: 'Play slideshow'})).toBeNull()
    blur()
    await userEvent.keyboard('p')
    expect(url()).toBe('/search/beach')
  })

  it('starts the slideshow on MediaPlayPause from a list', async () => {
    open('list')
    await ready.list()
    press('MediaPlayPause')
    await waitFor(() => expect(url()).toBe('/play?q=tag%3Asummer'))
  })

  it.each(['home', 'list', 'viewer', 'play'] as const)(
    'lists the %s keys on ? and closes the list on Escape', async name => {
      open(name)
      await ready[name]()
      blur()
      await userEvent.keyboard('?')
      await waitFor(() => expect(listed()).toEqual(labels[name]))
      const before = url()
      await userEvent.keyboard('{Escape}')
      await waitFor(() => expect(screen.queryByRole('complementary', {name: 'Shortcuts panel'})).toBeNull())
      expect(url()).toBe(before)
    })

  it('opens Shortcuts from Settings on Home at 390 px', async () => {
    await page.viewport(390, 844)
    open('home')
    await ready.home()
    await userEvent.click(screen.getByRole('button', {name: 'Settings'}))
    await userEvent.click(await screen.findByRole('button', {name: 'Shortcuts'}))
    expect(await screen.findByRole('complementary', {name: 'Shortcuts panel'})).toBeTruthy()
  })

  it.each(['viewer', 'play'] as const)('opens Shortcuts from the %s bar at 390 px', async name => {
    await page.viewport(390, 844)
    open(name)
    await ready[name]()
    await userEvent.click(screen.getByRole('button', {name: 'Shortcuts'}))
    const panel = await screen.findByRole('complementary', {name: 'Shortcuts panel'})
    await waitFor(() => expect(panel.getBoundingClientRect().bottom).toBeLessThanOrEqual(844))
    const bar = document.querySelector('.gallery-bar')!
    expect(bar.scrollWidth).toBeLessThanOrEqual(bar.clientWidth)
    await userEvent.keyboard('{Escape}')
    await waitFor(() => expect(screen.queryByRole('complementary', {name: 'Shortcuts panel'})).toBeNull())
  })

  it('offers no Play slideshow on a category, and p does nothing there', async () => {
    window.__homeGallery = {searchQuery: '',
      searchPage: searchPage([item({id: 'one'}), item({id: 'two'})])}
    renderGallery('/browse/albums')
    await screen.findByRole('heading', {name: '2024'})
    expect(screen.queryByRole('button', {name: 'Play slideshow'})).toBeNull()
    blur()
    await userEvent.keyboard('p')
    expect(url()).toBe('/browse/albums')
  })

  it('lists no photo movement or Play in a one-photo viewer', async () => {
    const body = searchPage([item({id: 'one'})])
    window.__homeGallery = {searchQuery: '', searchPage: body}
    worker.use(http.get('*/api/search.json', () => HttpResponse.json(body)))
    renderGallery('/view/one')
    await screen.findByRole('img', {name: 'Trips/Summer image.jpg'})
    blur()
    await userEvent.keyboard('?')
    await waitFor(() => expect(listed()).toEqual(['Close, then back to the photo, then back',
      'Show or hide shortcuts', 'Details', 'Similar photos', 'Show on map', 'Show photos around this time', 'Show or hide the buttons']))
  })

  it('lists no Play slideshow on Plugins', async () => {
    window.__homeGallery = {}
    worker.use(http.get('*/api/plugins.json', () => HttpResponse.json({data: []})))
    renderGallery('/plugin-status')
    await userEvent.keyboard('?')
    await waitFor(() => expect(listed()).toEqual(['Close, then back', 'Show or hide shortcuts']))
  })

  it.each(rows.flatMap(row => 'button' in row ? [[row.button, row.screen] as const] : []))(
    'finds the %s button on the %s screen', async (name, screenName) => {
      open(screenName)
      await ready[screenName]()
      expect(await screen.findByRole('button', {name: new RegExp(`^${name}`), hidden: true})).toBeTruthy()
    })

  it('toggles the slideshow on MediaPlayPause', async () => {
    open('play')
    await screen.findByRole('button', {name: 'Pause'})
    press('MediaPlayPause')
    expect(await screen.findByRole('button', {name: 'Play'})).toBeTruthy()
    press('MediaPlayPause')
    expect(await screen.findByRole('button', {name: 'Pause'})).toBeTruthy()
  })

  it('walks Home, Tab, Enter, p, the arrows, ? and Escape by keyboard only', async () => {
    window.__homeGallery = {searchQuery: ''}
    worker.use(http.get('*/api/search.json', ({request}) => HttpResponse.json({
      ...searchPage(['one', 'two', 'three'].map(id => item({id, play: 10}))),
      slideshow: new URL(request.url).searchParams.has('slideshow')})))
    renderGallery('/')
    for (let tab = 0; tab < 20 && !document.activeElement?.matches('[data-focus="category:all"]'); tab++)
      await userEvent.tab()
    await userEvent.keyboard('{Enter}')
    await waitFor(() => expect(url()).toBe('/photos?q='))
    await findTile('one')
    blur()
    await userEvent.keyboard('p')
    await waitFor(() => expect(url()).toBe('/play?q='))
    await waitFor(() => expect(slide()).toBe('one'))
    await userEvent.keyboard('{ArrowRight}')
    await waitFor(() => expect(slide()).toBe('two'))
    await userEvent.keyboard('{ArrowLeft}')
    await waitFor(() => expect(slide()).toBe('one'))
    await userEvent.keyboard('?')
    expect(await screen.findByRole('complementary', {name: 'Shortcuts panel'})).toBeTruthy()
    await userEvent.keyboard('{Escape}')
    await waitFor(() => expect(screen.queryByRole('complementary', {name: 'Shortcuts panel'})).toBeNull())
    await userEvent.keyboard('{Escape}')
    await waitFor(() => expect(url()).toBe('/photos?q='))
  })
})

describe('arrows on lists of rows', () => {
  afterEach(async () => { await page.viewport(1000, 700) })
  const months = Array.from({length: 8}, (_, index) => `Month ${index + 1}`)

  function library(total = months.length, empty = '') {
    window.__homeGallery = {}
    worker.use(http.get('*/api/suggest.json', ({request}) => {
      const params = new URL(request.url).searchParams
      if (params.get('browse') === 'home') return HttpResponse.json({categories:
        ['years', 'stories'].map(key => ({key, title: key, count: total, query: ''}))})
      const section = params.get('section')
      const offset = Number(params.get('offset'))
      if (!section) return HttpResponse.json({offset, total, sections: months.map((_, index) => {
        const title = `Month ${offset + index + 1}`
        return {key: title, title, count: 3, query: ''}
      })})
      const letters = section === empty ? [] : ['a', 'b', 'c']
      return HttpResponse.json({offset: 0, total: letters.length, groups: letters.map(letter => ({
        key: `${section} ${letter}`, kind: 'photo', title: section, count: 1, query: '',
        covers: [item({id: letter})]}))})
    }))
  }
  async function stories(total = months.length, empty = '') {
    library(total, empty)
    const rendered = renderGallery('/browse/stories')
    await waitFor(() => expect(screen.getAllByRole('link', {name: /^Open photo \d+ from Month 1$/})).toHaveLength(3))
    return rendered
  }
  const category = () => document.activeElement?.getAttribute('data-focus')
  const focused = () => document.activeElement?.getAttribute('data-group')
  async function arrow(key: string, card: string | null) {
    await userEvent.keyboard(`{Arrow${key}}`)
    await waitFor(() => expect(focused()).toBe(card))
  }

  it('walks along a row and down to rows that load as they come into view', async () => {
    await stories()
    blur()
    await arrow('Right', 'Month 1 a')
    await arrow('Left', 'Month 1 a')
    await arrow('Right', 'Month 1 b')
    for (const month of months.slice(1)) await arrow('Down', `${month} b`)
    await arrow('Down', 'Month 8 b')
    await arrow('Up', 'Month 7 b')
    await arrow('Right', 'Month 7 c')
  })

  it('reaches the paging button below the last row and returns', async () => {
    await stories(months.length + 1)
    blur()
    await arrow('Down', 'Month 1 a')
    for (const month of months.slice(1)) await arrow('Down', `${month} a`)
    await userEvent.keyboard('{ArrowDown}')
    expect(document.activeElement).toBe(screen.getByRole('button', {name: 'Next stories'}))
    await arrow('Up', 'Month 8 a')
  })

  it('walks from Home into the category strip and back', async () => {
    library()
    renderGallery('/')
    await screen.findAllByRole('link', {name: /^Open photo \d+ from Month 1$/})
    blur()
    await arrow('Right', 'Month 1 a')
    await arrow('Up', null)
    expect(category()).toBe('category:years')
    await userEvent.keyboard('{ArrowUp}{ArrowRight}')
    expect(category()).toBe('category:stories')
    await userEvent.keyboard('{ArrowLeft}')
    expect(category()).toBe('category:years')
    await arrow('Down', 'Month 1 a')
    await userEvent.keyboard('{Escape}')
    expect(url()).toBe('/')
  })

  it('goes back from a list with Escape', async () => {
    library()
    renderGallery('/')
    await userEvent.click(await screen.findByRole('button', {name: 'stories'}))
    await waitFor(() => expect(url()).toBe('/browse/stories'))
    await userEvent.keyboard('{Escape}')
    await waitFor(() => expect(url()).toBe('/'))
  })

  it('passes a row without pictures', async () => {
    await stories(months.length, 'Month 2')
    blur()
    await arrow('Down', 'Month 1 a')
    await arrow('Down', 'Month 3 a')
    await arrow('Up', 'Month 1 a')
  })

  it.each(['{ArrowDown}', '{Tab}'])('starts the next page at its first row, then %s', async key => {
    await stories(months.length + 48)
    const next = screen.getByRole('button', {name: 'Next stories'})
    next.focus()
    await userEvent.keyboard('{Enter}')
    await waitFor(() => expect(document.activeElement?.getAttribute('data-section')).toBe('Month 49'))
    await screen.findAllByRole('link', {name: /^Open photo \d+ from Month 49$/})
    await userEvent.keyboard(key)
    expect(document.activeElement?.closest('[data-section]')?.getAttribute('data-section')).toBe('Month 49')
    expect(document.activeElement?.matches(key === '{Tab}' ? 'a, button' : '.group-card')).toBe(true)
  })

  it('lists the arrows on Stories and leaves them to an open menu', async () => {
    await stories()
    blur()
    await userEvent.keyboard('?')
    await waitFor(() => expect(listed()).toEqual(['Close, then back', 'Show or hide shortcuts', 'Move between pictures']))
    await userEvent.keyboard('{Escape}')
    await page.viewport(390, 844)
    await userEvent.click(await screen.findByRole('button', {name: 'Settings'}))
    await userEvent.keyboard('{ArrowDown}{ArrowRight}')
    expect(focused()).toBeNull()
  })
})

describe('menu focus', () => {
  it('closes Settings when focus leaves it and returns focus to Settings on Escape', async () => {
    open('home')
    await ready.home()
    const settings = screen.getByRole('button', {name: 'Settings'})
    settings.focus()
    await userEvent.keyboard('{Enter}')
    expect(screen.getByRole('group', {name: 'Settings'})).toBeTruthy()
    await userEvent.tab()
    expect(screen.getByRole('group', {name: 'Settings'}).contains(document.activeElement)).toBe(true)
    await userEvent.keyboard('{Escape}')
    expect(screen.queryByRole('group', {name: 'Settings'})).toBeNull()
    expect(document.activeElement).toBe(settings)
    await userEvent.keyboard('{Enter}')
    for (let i = 0; i < 20 && screen.queryByRole('group', {name: 'Settings'}); i++) await userEvent.tab()
    expect(screen.queryByRole('group', {name: 'Settings'})).toBeNull()
  })
})

it('walks a person\'s photos with the arrows and opens one, as a TV remote does', async () => {
  window.__homeGallery = {searchQuery: 'tag:"person/Anna"', searchPage:
    searchPage(Array.from({length: 40}, (_, index) => item({id: `photo-${index}`})))}
  renderGallery(`/photos?${new URLSearchParams({q: 'tag:"person/Anna"'})}`)
  await findTile('photo-0')
  const focused = () => document.activeElement!.closest<HTMLElement>('[data-photo]')?.dataset.photo
  await userEvent.keyboard('{ArrowDown}')
  await waitFor(() => expect(focused()).toBe('photo-0'))
  await userEvent.keyboard('{ArrowRight}')
  expect(focused()).toBe('photo-1')
  const left = document.activeElement!.getBoundingClientRect().left
  await userEvent.keyboard('{ArrowDown}')
  await waitFor(() => expect(Number(focused()!.split('-')[1])).toBeGreaterThan(1))
  expect(Math.abs(document.activeElement!.getBoundingClientRect().left - left)).toBeLessThan(150)
  const chosen = focused()
  await userEvent.keyboard('{Enter}')
  await waitFor(() => expect(url()).toContain(`/view/${chosen}`))
})
