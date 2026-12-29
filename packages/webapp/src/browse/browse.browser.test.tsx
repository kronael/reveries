import { act, fireEvent, screen, waitFor } from '@testing-library/react'
import { afterEach, describe, expect, it, vi } from 'vitest'
import { page, userEvent } from 'vitest/browser'
import { delay, http, HttpResponse } from 'msw'
import { findTile, renderGallery, tile, tiles, menuAction } from '../test/gallery'
import { item, searchPage, suggested } from '../test/fixtures'
import { worker } from '../test/server'

afterEach(async () => { await page.viewport(1000, 700) })

/** Home's year rails preserve exact group queries on small screens. */
describe('basic browse', () => {
  /** Users show pictures and follow controls; following refreshes their tag rails. */
  it('shows users with pictures and follows one', async () => {
    const user = {username: 'bob', follows: []}
    window.__homeGallery = {user}
    let sections = 0
    let groups = 0
    const posts: string[] = []
    worker.use(
      http.get('*/api/suggest.json', ({request}) => {
        const params = new URL(request.url).searchParams
        if (params.get('browse') === 'home') return HttpResponse.json({
          categories: [{key: 'users', title: 'Users', count: 2, query: ''}]})
        if (params.get('browse') !== 'users') return HttpResponse.json(suggested)
        if (!params.has('section')) {
          sections++
          return HttpResponse.json({offset: 0, total: 2, sections: [
            {key: 'alice', title: 'Alice', count: 1, query: '',
              cover: 'a-image-preview-128.jpg'},
            {key: 'bob', title: 'Bob', count: 0, query: ''},
          ]})
        }
        groups++
        return HttpResponse.json({offset: 0,
          total: params.get('section') === 'alice' ? 1 : 0,
          groups: params.get('section') === 'alice' ? [{key: 'tag:@alice/summer',
            title: 'summer', kind: 'tag', count: 1,
            query: 'tag:"@alice/summer"', covers: []}] : []})
      }),
      http.post('*/auth/follow', async ({request}) => {
        posts.push(await request.text())
        return new HttpResponse(null, {status: 204})
      }),
    )
    renderGallery('/browse/users')
    const checkbox = await screen.findByRole('checkbox', {name: "Show tags for Alice"})
    const alice = screen.getByRole('heading', {name: 'Alice'}).closest('section')!
    const bob = screen.getByRole('heading', {name: 'Bob'}).closest('section')!
    expect(document.querySelectorAll('[data-section]')).toHaveLength(2)
    expect(alice.querySelector('img.avatar')?.getAttribute('src'))
      .toContain('/files/a-image-preview-128.jpg')
    expect(bob.querySelector('input')).toBeNull()
    expect(screen.getByRole('heading', {name: 'Users'})).toBeTruthy()
    expect(alice.textContent).toContain('1 tagged photo')
    expect(screen.getByText(/Turn on Show tags to see/)).toBeTruthy()
    expect(screen.queryByRole('link', {name: 'Manage users'})).toBeNull()
    await screen.findByRole('link', {name: /summer/})
    expect(bob.textContent).toContain('No tags yet')
    expect((checkbox as HTMLInputElement).checked).toBe(false)
    const before = {sections, groups}
    await userEvent.click(checkbox)
    await waitFor(() => expect(posts).toEqual(['user=alice&show=1']))
    await waitFor(() => {
      expect(sections).toBeGreaterThan(before.sections)
      expect(groups).toBeGreaterThan(before.groups)
    })
    expect((checkbox as HTMLInputElement).checked).toBe(true)
    await userEvent.click(checkbox)
    await waitFor(() => expect(posts).toEqual(['user=alice&show=1', 'user=alice&show=']))
  })

  /** A category screen offers Search in the main bar. */
  it('offers Search on a category', async () => {
    window.__homeGallery = {}
    worker.use(http.get('*/api/suggest.json', ({request}) => {
      const params = new URL(request.url).searchParams
      if (params.get('browse') === 'home') return HttpResponse.json({
        categories: [{key: 'albums', title: 'Albums', count: 0, query: ''}]})
      if (params.has('browse')) return HttpResponse.json({offset: 0, total: 0, sections: []})
      return HttpResponse.json(suggested)
    }))
    renderGallery('/browse/albums')
    await screen.findByRole('navigation', {name: 'Photo categories'})
    expect(screen.getByRole('button', {name: 'Search'})).toBeTruthy()
  })

  it('shows the search field and suggestions at /search/', async () => {
    window.__homeGallery = {}
    renderGallery('/search/')
    expect(await screen.findByRole('textbox', {name: 'Search photos, tags, places'})).toBeTruthy()
    expect(await screen.findByText(/^Describe a photo/)).toBeTruthy()
  })

  it('keeps the result count in one piece beside a long heading', async () => {
    await page.viewport(390, 844)
    const title = 'Results for “' + 'horse '.repeat(12) + '”'
    window.__homeGallery = {searchQuery: 'horse '.repeat(12).trim(),
      searchPage: {...searchPage([item({id: 'one'}), item({id: 'two'})]), title}}
    renderGallery('/search/' + encodeURIComponent('horse '.repeat(12).trim()))
    const count = await screen.findByText('2 photos')
    expect(count.getBoundingClientRect().height).toBeLessThan(24)
    expect(count.getBoundingClientRect().width).toBeGreaterThan(50)
    const heading = screen.getByRole('heading', {name: title})
    expect(heading.getBoundingClientRect().width).toBe(1)
    await userEvent.click(screen.getByRole('textbox'))
    await userEvent.fill(screen.getByRole('textbox'), 'another query')
    await userEvent.keyboard('{Escape}')
    expect(heading.getBoundingClientRect().width).toBeGreaterThan(100)
    expect(count.getBoundingClientRect().height).toBeLessThan(24)
  })

  /** An admin finds the user management page from Users. */
  it('links an admin from Users to Manage users', async () => {
    window.__homeGallery = {user: {username: 'root', admin: true}}
    worker.use(http.get('*/api/suggest.json', ({request}) => {
      const params = new URL(request.url).searchParams
      if (params.get('browse') === 'home') return HttpResponse.json({
        categories: [{key: 'years', title: 'Years', count: 1, query: ''}, {key: 'users', title: 'Users', count: 0, query: ''}]})
      if (params.get('browse') === 'users') return HttpResponse.json({offset: 0, total: 0, sections: []})
      if (params.has('browse')) return HttpResponse.json({offset: 0, total: 0, sections: []})
      return HttpResponse.json(suggested)
    }))
    renderGallery('/browse/years')
    const navigation = await screen.findByRole('navigation', {name: 'Photo categories'})
    expect(navigation.textContent).not.toContain('Users')
    await userEvent.click(screen.getByRole('button', {name: 'Settings'}))
    expect(screen.getByRole('link', {name: 'Admin'}).getAttribute('href')).toMatch(/\/admin\/$/)
    await userEvent.click(screen.getByRole('button', {name: 'Users'}))
    expect((await screen.findByRole('link', {name: 'Manage users'})).getAttribute('href')).toMatch(/\/admin\/$/)
  })

  it.each([
    {user: {username: 'bob'}},
    {user: undefined},
  ])('hides Admin in Settings for $user', async ({user}) => {
    window.__homeGallery = {user}
    renderGallery('/')
    await userEvent.click(await screen.findByRole('button', {name: 'Settings'}))
    expect(screen.queryByRole('link', {name: 'Admin'})).toBeNull()
  })

  /** A follow outlives leaving the Users screen, and so does an unfollow. */
  it('keeps the follow state when returning to Users', async () => {
    const user = {username: 'bob', follows: []}
    window.__homeGallery = {user}
    worker.use(
      http.get('*/api/suggest.json', ({request}) => {
        const params = new URL(request.url).searchParams
        if (params.get('browse') === 'home') return HttpResponse.json({
          categories: [{key: 'users', title: 'Users', count: 1, query: ''}]})
        if (params.get('browse') !== 'users') return HttpResponse.json(suggested)
        if (params.has('section')) return HttpResponse.json({offset: 0, total: 0, groups: []})
        return HttpResponse.json({offset: 0, total: 1,
          sections: [{key: 'alice', title: 'Alice', count: 0, query: ''}]})
      }),
      http.post('*/auth/follow', () => new HttpResponse(null, {status: 204})),
    )
    const {router} = renderGallery('/browse/users')
    const label = "Show tags for Alice"
    for (const checked of [true, false]) {
      await userEvent.click(await screen.findByRole('checkbox', {name: label}))
      await waitFor(() => expect(user.follows).toEqual(checked ? ['alice'] : []))
      await act(() => router.navigate('/'))
      await waitFor(() => expect(screen.queryByRole('checkbox', {name: label})).toBeNull())
      await act(() => router.navigate('/browse/users'))
      const checkbox = await screen.findByRole('checkbox', {name: label})
      expect((checkbox as HTMLInputElement).checked).toBe(checked)
    }
  })

  /** A failed follow shows the server's message beside a checked follow control. */
  it('shows a follow error beside the user', async () => {
    const user = {username: 'bob', follows: ['alice']}
    window.__homeGallery = {user}
    let sections = 0
    worker.use(
      http.get('*/api/suggest.json', ({request}) => {
        const params = new URL(request.url).searchParams
        if (params.get('browse') === 'home') return HttpResponse.json({
          categories: [{key: 'users', title: 'Users', count: 1, query: ''}]})
        if (params.has('section')) return HttpResponse.json({offset: 0, total: 0, groups: []})
        sections++
        return HttpResponse.json({offset: 0, total: 1,
          sections: [{key: 'alice', title: 'Alice', count: 0, query: ''}]})
      }),
      http.post('*/auth/follow', () => HttpResponse.json({
        error: {message: 'Could not save follows'},
      }, {status: 500})),
    )
    renderGallery('/browse/users')
    const checkbox = await screen.findByRole('checkbox', {name: "Show tags for Alice"})
    expect((checkbox as HTMLInputElement).checked).toBe(true)
    await userEvent.click(checkbox)
    const alert = await screen.findByRole('alert')
    expect(alert.textContent).toBe('Could not save follows')
    expect(alert.closest('.rail-heading')?.contains(checkbox)).toBe(true)
    expect(sections).toBe(1)
  })

  /** Users requires a signed-in user, including on a copied category URL. */
  it('sends an anonymous Users visit to Photos', async () => {
    renderGallery('/browse/users')
    await waitFor(() => expect(screen.getByLabelText('Current URL').textContent).toBe('/photos'))
    expect(await findTile('photo-1')).toBeTruthy()
    expect(screen.queryByRole('checkbox')).toBeNull()
  })

  /** People is one grid of small face pictures over all years; a name shows only when there is one. */
  it('shows everyone in one grid of faces, three in a row on a phone', async () => {
    await page.viewport(390, 844)
    const requests: URLSearchParams[] = []
    const person = (index: number) => ({key: `face:p${index}.0`, kind: 'person', count: index ? 1 : 3,
      title: index === 1 ? 'Anna' : 'Unnamed person', query: `(face:p${index}.0)`, covers: [], face: `p${index}.0`})
    worker.use(http.get('*/api/suggest.json', ({request}) => {
      const params = new URL(request.url).searchParams
      requests.push(params)
      if (params.get('browse') === 'home') return HttpResponse.json({
        categories: [{key: 'people', title: 'People', count: 60, query: ''}]})
      const all = [{key: 'object:person', kind: 'object', title: 'Photos with people', count: 70,
        query: '(object:person)', covers: []}, ...Array.from({length: 60}, (_, index) => person(index))]
      return HttpResponse.json({offset: 0, total: all.length, groups: all})
    }))
    renderGallery('/browse/people')
    const cards = await screen.findAllByRole('link', {name: /person|Anna/})
    expect(requests.filter(params => params.get('browse') === 'people').map(params => params.get('section'))).toEqual(['all'])
    expect(document.querySelector('.group-rail')).toBeNull()
    const grid = [...document.querySelectorAll<HTMLElement>('.people-grid .group-card')]
    expect(grid).toHaveLength(60)
    expect(grid.filter(card => card.offsetTop === grid[0].offsetTop)).toHaveLength(3)
    const [unnamed, anna] = grid
    const face = unnamed.querySelector('img')!
    expect(face.getAttribute('src')).toMatch(/\/files\/faces\/p0\.0$/)
    expect(face.getAttribute('loading')).toBe('lazy')
    const box = unnamed.querySelector('.group-cover')!.getBoundingClientRect()
    expect(Math.round(box.width)).toBe(Math.round(box.height))
    expect(screen.getByRole('link', {name: 'Unnamed person 3 photos'})).toBe(unnamed)
    expect(unnamed.querySelector('strong')!.getBoundingClientRect().width).toBe(1)
    expect(anna.querySelector('strong')!.getBoundingClientRect().width).toBeGreaterThan(20)
    expect(screen.getByRole('link', {name: 'Photos with people 70'}).getBoundingClientRect().bottom)
      .toBeLessThanOrEqual(unnamed.getBoundingClientRect().top)
    expect(cards.length).toBeGreaterThan(3)
    await userEvent.keyboard('{ArrowRight}{ArrowRight}{ArrowDown}')
    expect(document.activeElement).toBe(grid[4])
    expect(screen.queryByRole('button', {name: /^(Next|Previous) people$/})).toBeNull()
  })

  /** Back from a person returns to the same place and card. */
  it('returns from a person to the card and the scroll position', async () => {
    await page.viewport(390, 844)
    worker.use(http.get('*/api/suggest.json', ({request}) => {
      const params = new URL(request.url).searchParams
      if (params.get('browse') === 'home') return HttpResponse.json({
        categories: [{key: 'people', title: 'People', count: 60, query: ''}]})
      return HttpResponse.json({offset: 0, total: 100, groups: Array.from({length: 100}, (_, index) => ({
        key: `face:p${index}.0`, kind: 'person', title: 'Unnamed person', count: 3,
        query: `(face:p${index}.0)`, covers: [], face: `p${index}.0`}))})
    }))
    renderGallery('/browse/people')
    const card = await waitFor(() => {
      const found = document.querySelector<HTMLElement>('[data-group="face:p75.0"]')
      expect(found).toBeTruthy()
      return found!
    })
    card.scrollIntoView({block: 'nearest'})
    const top = card.getBoundingClientRect().top
    await userEvent.click(card)
    await userEvent.click(await screen.findByRole('button', {name: 'Back'}))
    await waitFor(() => {
      const restored = document.querySelector<HTMLElement>('[data-group="face:p75.0"]')!
      expect(document.activeElement).toBe(restored)
      expect(Math.abs(restored.getBoundingClientRect().top - top)).toBeLessThanOrEqual(1)
    })
    expect(screen.getByLabelText('Current URL').textContent).toBe('/browse/people')
  })

  /** Ordinary covers place one to four photos in fixed cells that keep their size while images load. */
  it('shows group mosaics in fixed cells', async () => {
    const cell = (id: string) => item({id, previews: [`${id}-image-preview-320.jpg`, `${id}-image-preview-1024.jpg`]})
    worker.use(
      http.get('*/files/held-*', async () => { await delay('infinite') }),
      http.get('*/api/suggest.json', ({request}) => {
        const params = new URL(request.url).searchParams
        if (params.get('browse') === 'home') return HttpResponse.json({
          categories: [{key: 'albums', title: 'Albums', count: 4, query: ''}]})
        if (!params.has('section')) return HttpResponse.json({offset: 0, total: 1,
          sections: [{key: '2024', title: '2024', count: 4, query: 'year:2024'}]})
        return HttpResponse.json({offset: 0, total: 4, groups: [1, 2, 3, 4].map(count => ({
          key: `tag:${count}`, kind: 'tag', title: `Cells ${count}`, count, query: `tag:${count}`,
          covers: ['a', 'held-b', 'c', 'd'].slice(0, count).map(cell)}))})
      }),
    )
    renderGallery('/browse/albums')
    const cells = async (count: number) => {
      const link = await screen.findByRole('link', {name: new RegExp(`Cells ${count}`)})
      const cover = link.querySelector('.group-cover')!.getBoundingClientRect()
      return [...link.querySelectorAll('img')].map(image => {
        const box = image.getBoundingClientRect()
        return [image.dataset.id, Math.round((box.left - cover.left) / cover.width * 4),
          Math.round((box.top - cover.top) / cover.height * 4),
          Math.round(box.width / cover.width * 4), Math.round(box.height / cover.height * 4)]
      })
    }
    expect(await cells(1)).toEqual([['a', 0, 0, 4, 4]])
    expect(await cells(2)).toEqual([['a', 0, 0, 2, 4], ['held-b', 2, 0, 2, 4]])
    expect(await cells(3)).toEqual([['a', 0, 0, 2, 4], ['held-b', 2, 0, 2, 2], ['c', 2, 2, 2, 2]])
    expect(await cells(4)).toEqual([['a', 0, 0, 2, 2], ['held-b', 2, 0, 2, 2],
      ['c', 0, 2, 2, 2], ['d', 2, 2, 2, 2]])
    const single = screen.getByRole('link', {name: /Cells 1/}).querySelector('img')!
    const mosaic = screen.getByRole('link', {name: /Cells 4/}).querySelector('img')!
    expect(single.getAttribute('src')).toContain('/files/a-image-preview-1024.jpg')
    expect(mosaic.getAttribute('src')).toContain('/files/a-image-preview-320.jpg')
  })

  /** Browse lists years and albums; submitting Search opens matching photos. */
  it('shows year rows with albums on Browse', async () => {
    window.__homeGallery = {}
    worker.use(http.get('*/api/search.json', () => HttpResponse.json({...searchPage(), title: 'Tag summer'})))
    worker.use(http.get('*/api/suggest.json', async ({request}) => {
      const params = new URL(request.url).searchParams
      if (!params.has('browse')) return HttpResponse.json(suggested)
      if (params.get('browse') === 'home') {
        await delay(150)
        return HttpResponse.json({level: 'home',
          categories: [{key: 'years', title: 'Years', count: 2, query: ''}]})
      }
      const year = params.get('section')
      return HttpResponse.json({offset: 0, total: year ? 1 : 2,
        sections: year ? [] : ['2025', '2024'].map(key => ({key, title: key,
          count: 1, query: `year:${key}`})), groups: year ? [{key: 'tag:summer',
          kind: 'tag', title: 'Summer', count: 1, query: `year:${year} tag:summer`,
          covers: []}] : []})
    }))
    renderGallery('/browse/years')
    await screen.findByRole('heading', {name: '2025'})
    expect(screen.getAllByRole('heading').map(heading => heading.textContent)).toEqual(['2025', '2024'])
    // The card All of 2025 has the count.
    expect(document.querySelector('.rail-heading')!.textContent).toBe('2025')
    const rail = screen.getByLabelText('2025 groups')
    await waitFor(() => expect(rail.querySelector('a')?.getAttribute('href'))
      .toBe('/photos?q=year%3A2025+tag%3Asummer'))
    expect(screen.queryByRole('button', {name: 'Select photos'})).toBeNull()
    expect(screen.getByLabelText('Current URL').textContent).toBe('/browse/years')
    expect((await screen.findByRole('button', {name: 'Years'})).getAttribute('aria-current')).toBe('page')
    await userEvent.click(screen.getByRole('button', {name: 'Search'}))
    await userEvent.fill(screen.getByRole('textbox'), 'tag:summer')
    await userEvent.keyboard('{Enter}')
    await screen.findByRole('heading', {name: 'Tag summer'})
    expect(screen.getByLabelText('Current URL').textContent).toBe('/search/tag%3Asummer')
    expect(await screen.findByRole('button', {name: /^Open /})).toBeTruthy()
    expect(screen.queryByRole('navigation', {name: 'Photo categories'})).toBeNull()
    await userEvent.click(screen.getByRole('button', {name: 'Browse'}))
    await screen.findByRole('heading', {name: '2025'})
    expect(screen.getByLabelText('Current URL').textContent).toBe('/browse/years')
  })

  /** Browse without Years opens the first available category without a Back bounce. */
  it('opens the first available category when no Years exist and never loops', async () => {
    worker.use(http.get('*/api/suggest.json', ({request}) => {
      const params = new URL(request.url).searchParams
      if (params.get('browse') === 'home') return HttpResponse.json({level: 'home',
        categories: [{key: 'stories', title: 'Stories', count: 1, query: ''}, {key: 'all', title: 'All photos', count: 1, query: ''}]})
      return HttpResponse.json({offset: 0, total: 1, sections: [{key: 's1', title: 'Story 1', count: 1, query: 'story:s1'}], groups: []})
    }))
    const {router} = renderGallery('/photos')
    await findTile('photo-1')
    await userEvent.click(screen.getByRole('button', {name: 'Browse'}))
    await waitFor(() => expect(screen.getByLabelText('Current URL').textContent).toBe('/browse/stories'))
    expect(await screen.findByRole('heading', {name: 'Story 1'})).toBeTruthy()
    expect(screen.queryByRole('button', {name: 'Years'})).toBeNull()
    await act(() => router.navigate(-1))
    await waitFor(() => expect(screen.getByLabelText('Current URL').textContent).toBe('/photos'))
  })

  /** Browse in an empty gallery shows a message instead of looping or rendering blank. */
  it('shows No photos yet on Browse when the gallery is empty', async () => {
    worker.use(http.get('*/api/suggest.json', () => HttpResponse.json({level: 'home', categories: []})))
    renderGallery('/browse/years')
    expect(await screen.findByText('No photos yet.')).toBeTruthy()
    expect(screen.getByLabelText('Current URL').textContent).toBe('/browse/years')
  })

  /** Years opens /browse/years, without the search a category carries. */
  it.each([
    ['/browse/albums', '/browse/years'],
    ['/browse/albums?q=tag%3Asummer', '/browse/years'],
    ['/browse/years', '/browse/years'],
  ])('opens Years from %s at %s', async (path, target) => {
    renderGallery(path)
    await screen.findByRole('heading', {name: '2024'})
    await userEvent.click(screen.getByRole('button', {name: 'Years'}))
    await waitFor(() => expect(screen.getByLabelText('Current URL').textContent).toBe(target))
    expect(await screen.findByRole('heading', {name: '2024'})).toBeTruthy()
    expect((await screen.findByRole('button', {name: 'Years'})).getAttribute('aria-current')).toBe('page')
  })

  it.each([[390, 844], [1440, 900], [320, 700]])('renders plain rails at %s by %s', async (width, height) => {
    await page.viewport(width, height)
    window.__homeGallery = {}
    const {router} = renderGallery('/browse/years')
    const card = await screen.findByRole('link', {name: /Summer/})
    const rail = screen.getByLabelText('2024 groups')
    expect(card.getBoundingClientRect().width).toBeLessThanOrEqual(width < 768 ? (width - 32) * .85 : 280)
    expect(document.documentElement.scrollWidth).toBeLessThanOrEqual(width)
    expect(getComputedStyle(rail).scrollSnapType).toBe('x mandatory')
    expect(getComputedStyle(rail).scrollbarWidth).toBe('none')
    expect(rail.offsetHeight - rail.clientHeight).toBe(0)
    expect(document.querySelector('canvas')).toBeNull()
    await page.screenshot({path: `.vitest/attachments/reveries-v1-rail-${width}.png`})
    await userEvent.click(card)
    await waitFor(() => expect(screen.getByLabelText('Current URL').textContent)
      .toBe('/photos?q=year%3A2024+tag%3Asummer'))
    await act(() => router.navigate(-1))
    const restored = await screen.findByRole('link', {name: /Summer/})
    await waitFor(() => expect(document.activeElement).toBe(restored))
  })

  /** A group page names its group and count in the bar and the tab title. */
  it('names a group page with its count in the bar and document title', async () => {
    window.__homeGallery = {}
    worker.use(http.get('*/api/search.json', () => HttpResponse.json({
      ...searchPage([item({id: 'one'}), item({id: 'two'})]), title: 'Summer'})))
    renderGallery('/browse/years')
    await userEvent.click(await screen.findByRole('link', {name: /Summer/}))
    await waitFor(() => expect(document.querySelector('.page-title')?.textContent).toBe('Summer · 2 photos'))
    expect(document.title).toBe('Summer · 2 photos · Reveries')
  })

  /** A result of only videos counts videos in the bar. */
  it('counts a video-only result as videos', async () => {
    window.__homeGallery = {searchQuery: 'type:video',
      searchPage: {...searchPage([item({id: 'clip', type: 'video'})]), title: 'Videos'}}
    renderGallery('/photos?q=type%3Avideo')
    await waitFor(() => expect(document.querySelector('.page-title')?.textContent).toBe('Videos · 1 video'))
  })

  /** Free text is labelled as visual matches; a mixed result counts items. */
  it('shows the server title of free-text results and counts mixed results as items', async () => {
    window.__homeGallery = {searchQuery: 'a horse',
      searchPage: {...searchPage([item({id: 'one'}), item({id: 'clip', type: 'video'})]),
        title: 'Results for “a horse”'}}
    renderGallery('/search/a%20horse')
    expect(await screen.findByRole('heading', {name: 'Results for “a horse”'})).toBeTruthy()
    expect(screen.getByText('2 photos')).toBeTruthy()
  })

  /** A reloaded group page carries the title its card list shows. */
  it('names a reloaded group page like its card', async () => {
    window.__homeGallery = {searchQuery: 'year:2024 tag:summer',
      searchPage: {...searchPage([item({id: 'one'}), item({id: 'two'})]), title: 'Summer'}}
    renderGallery('/photos?q=year%3A2024+tag%3Asummer')
    await waitFor(() => expect(document.querySelector('.page-title')?.textContent).toBe('Summer · 2 photos'))
    expect(document.title).toBe('Summer · 2 photos · Reveries')
  })

  /** A category the home payload does not offer replaces history with the first available category. */
  it('sends an absent category to the first available category', async () => {
    window.__homeGallery = {}
    renderGallery('/browse/places')
    await waitFor(() => expect(screen.getByLabelText('Current URL').textContent).toBe('/browse/years'))
  })

  /** A tag search reads as a label in the heading while the input keeps the query. */
  it('labels a tag search heading and keeps the raw query in the input', async () => {
    worker.use(http.get('*/api/search.json', () => HttpResponse.json({...searchPage(), title: 'Tag summer'})))
    renderGallery('/search/tag%3Asummer')
    expect(await screen.findByRole('heading', {name: 'Tag summer'})).toBeTruthy()
    expect((screen.getByRole('textbox') as HTMLInputElement).value).toBe('tag:summer')
  })

  /** Doubled text in tall year sections permits an interior position and direct exit to the next year. */
  it('reads enlarged year sections and reaches the next year', async () => {
    await page.viewport(390, 300)
    window.__homeGallery = {}
    worker.use(http.get('*/api/suggest.json', ({request}) => {
      const params = new URL(request.url).searchParams
      if (params.get('browse') === 'home') return HttpResponse.json({level: 'home',
        categories: [{key: 'years', title: 'Years', count: 2, query: ''}]})
      const year = params.get('section')
      return HttpResponse.json({offset: 0, total: year ? 1 : 2,
        sections: year ? [] : ['2024', '2023'].map(key => ({key, title: key,
          count: 1, query: `year:${key}`})), groups: year ? [{key: `tag:${year}:summer`,
          kind: 'tag', title: 'Summer photographs from the mountains and the coast',
          count: 1, query: `year:${year} tag:summer`, covers: [item()]}] : []})
    }))
    renderGallery('/browse/years')
    await screen.findAllByRole('link', {name: /Summer photographs/})
    const years = document.querySelector<HTMLElement>('.year-sections')!
    const first = years.querySelector<HTMLElement>('[data-section="2024"]')!
    const second = years.querySelector<HTMLElement>('[data-section="2023"]')!
    const fonts = Array.from(years.querySelectorAll<HTMLElement>('h2, strong, small, .rail-heading span'))
      .map(text => ({text, size: parseFloat(getComputedStyle(text).fontSize)}))
    act(() => fonts.forEach(({text, size}) => { text.style.fontSize = `${size * 2}px` }))
    for (const {text, size} of fonts) expect(parseFloat(getComputedStyle(text).fontSize)).toBe(size * 2)
    expect(first.getBoundingClientRect().height).toBeGreaterThan(years.clientHeight + 80)
    act(() => { years.scrollTop = 80; fireEvent.scroll(years) })
    await waitFor(() => {
      expect(years.scrollTop).toBeGreaterThan(2)
      expect(first.getBoundingClientRect().bottom).toBeGreaterThan(years.getBoundingClientRect().bottom)
    })
    act(() => { years.scrollTop += second.getBoundingClientRect().top - years.getBoundingClientRect().top;
      fireEvent.scroll(years) })
    await waitFor(() => expect(Math.abs(second.getBoundingClientRect().top - years.getBoundingClientRect().top))
      .toBeLessThanOrEqual(2))
    expect(first.getBoundingClientRect().bottom).toBeLessThanOrEqual(years.getBoundingClientRect().top + 2)
  })

  /** All photos reloads the newest photos when its visible photo was removed. */
  it('refreshes All photos to the newest photos after its anchor is removed', async () => {
    class Source {
      static current: Source
      onmessage: ((event: {data: string}) => void) | null = null
      constructor() { Source.current = this }
      close() {}
    }
    vi.stubGlobal('EventSource', Source)
    window.__homeGallery = {searchQuery: '', searchPage: searchPage(Array.from({length: 6}, (_, index) =>
      item({id: `old-${index}`})))}
    const requests: URLSearchParams[] = []
    worker.use(http.get('*/api/search.json', ({request}) => {
      const params = new URL(request.url).searchParams
      requests.push(params)
      return HttpResponse.json(searchPage(Array.from({length: 6}, (_, index) =>
        item({id: `new-${index}`, previews: ['image-preview-1920.jpg']}))))
    }))
    renderGallery('/photos?q=')
    expect(tiles('old-')).toHaveLength(6)
    act(() => Source.current.onmessage!({data: JSON.stringify({type: 'server', action: 'databaseReloaded'})}))
    await findTile('new-0')
    const newest = tiles('new-')
    expect(newest).toHaveLength(6)
    for (const button of newest) expect(button.querySelector('img')?.getAttribute('src')).toContain('image-preview-1920.jpg')
    expect(tiles('old-')).toHaveLength(0)
    expect(requests.map(params => params.get('around'))).toEqual(['old-0'])
    expect(requests[0].get('q')).toBe('')
    expect(requests[0].get('offset')).toBe('0')
    expect(screen.queryByRole('alert')).toBeNull()
  })

  /** Unknown category links replace the current entry with Photos. */
  it.each(['/browse/unknown', '/browse'])('returns unsupported category %s to Photos', async path => {
    window.__homeGallery = {}
    renderGallery(path)
    expect(await findTile('photo-1')).toBeTruthy()
    expect(screen.getByLabelText('Current URL').textContent).toBe('/photos')
  })

  /** Legacy annotations cannot enable diagnostics, and explicit off persists. */
  it('requires explicit debug consent and saves animation opt-out', async () => {
    localStorage.setItem('gallery-single-view', JSON.stringify({state: {showAnnotations: true}}))
    renderGallery('/')
    await userEvent.click(screen.getByRole('button', {name: 'Settings'}))
    expect(screen.getByText('Advanced').closest('details')!.open).toBe(false)
    await userEvent.click(screen.getByText('Advanced'))
    const annotations = screen.getByRole('checkbox', {name: 'Show found faces and objects'})
    const animations = screen.getByRole('checkbox', {name: 'Animations'})
    expect((annotations as HTMLInputElement).checked).toBe(false)
    expect((animations as HTMLInputElement).checked).toBe(true)
    await userEvent.click(annotations)
    await userEvent.click(annotations)
    await userEvent.click(animations)
    const state = JSON.parse(localStorage.getItem('gallery-single-view')!).state
    expect(state.debugAnnotations).toBe(false)
    expect(state.reduceMotion).toBe(true)
    expect(annotations.closest('label')!.getBoundingClientRect().height).toBeGreaterThanOrEqual(44)
    await userEvent.keyboard('{Escape}')
    expect(screen.queryByRole('checkbox')).toBeNull()
  })

  it('forgets an Animations setting that was saved without a choice', async () => {
    localStorage.setItem('gallery-single-view', JSON.stringify({state: {reduceMotion: true}, version: 0}))
    renderGallery('/')
    await userEvent.click(screen.getByRole('button', {name: 'Settings'}))
    expect((screen.getByRole('checkbox', {name: 'Animations'}) as HTMLInputElement).checked).toBe(true)
  })

  /** Returning to Photos keeps a viewer excursion reachable without restoring search. */
  it('returns from Photos to the exact viewer and query', async () => {
    window.__homeGallery = {searchQuery: 'tag:summer',
      searchPage: searchPage([item({id: 'one'})])}
    const {router} = renderGallery('/photos?q=tag%3Asummer')
    await userEvent.click(tile('one')!)
    await screen.findByRole('img', {name: 'Trips/Summer image.jpg'})
    await userEvent.click(screen.getByRole('button', {name: 'Photos'}))
    await waitFor(() => expect(screen.getByLabelText('Current URL').textContent).toBe('/photos'))
    await act(() => router.navigate(-1))
    await waitFor(() => expect(screen.getByLabelText('Current URL').textContent)
      .toBe('/view/one?q=tag%3Asummer'))
  })

  /** A direct group link names its group, and tiles name their date and first tag. */
  it('names a direct group link and its tiles', async () => {
    const query = '(year:2024) (path:"Trips/Summer")'
    window.__homeGallery = {searchQuery: query,
      searchPage: {...searchPage([item({id: 'one'}), item({id: 'two', type: 'video', tags: []})]),
        title: '2024 · Folder Trips/Summer'}}
    renderGallery(`/photos?${new URLSearchParams({q: query})}`)
    await findTile('one')
    expect(document.querySelector('.page-title')!.textContent).toBe('2024 · Folder Trips/Summer · 2 photos')
    expect(tile('one')!.getAttribute('aria-label')).toBe('Open photo from 1 June 2024, tagged summer')
    expect(tile('two')!.getAttribute('aria-label')).toBe('Open video from 1 June 2024')
  })

  /** Reopening Search with its shortcut restores submitted results and the unfinished draft. */
  it('reopens submitted search with the keyboard shortcut', async () => {
    worker.use(http.get('*/api/search.json', () => HttpResponse.json({...searchPage(), title: 'Tag summer'})))
    renderGallery('/search/tag%3Asummer')
    await userEvent.click(await screen.findByRole('textbox'))
    await userEvent.fill(screen.getByRole('textbox'), 'unfinished summer draft')
    await userEvent.keyboard('{Escape}')
    await userEvent.click(screen.getByRole('button', {name: 'Browse'}))
    await screen.findByRole('heading', {name: '2024'})
    await userEvent.keyboard('/')
    await waitFor(() => expect(screen.getByLabelText('Current URL').textContent)
      .toBe('/search/tag%3Asummer'))
    const input = screen.getByRole('textbox') as HTMLInputElement
    expect(document.activeElement).toBe(input)
    expect(input.value).toBe('unfinished summer draft')
    expect(await screen.findByRole('heading', {name: 'Tag summer'})).toBeTruthy()
    expect(await screen.findByRole('button', {name: /^Open /})).toBeTruthy()
  })

  /** Each history entry restores its submitted query and its separate unfinished draft. */
  it('restores two search histories without overwriting their drafts', async () => {
    const {router} = renderGallery('/search/tag%3Asummer')
    await userEvent.click(await screen.findByRole('textbox'))
    await userEvent.fill(screen.getByRole('textbox'), 'unfinished summer draft')
    await userEvent.click(await screen.findByRole('button', {name: /^Open /}))
    await screen.findByRole('img', {name: 'Trips/Summer image.jpg'})
    await userEvent.click(screen.getByRole('button', {name: 'Photos'}))
    await userEvent.click(await screen.findByRole('button', {name: 'Search'}))
    await userEvent.fill(screen.getByRole('textbox'), 'tag:winter')
    await userEvent.keyboard('{Enter}')
    await waitFor(() => expect(screen.getByLabelText('Current URL').textContent).toBe('/search/tag%3Awinter'))
    await userEvent.click(await screen.findByRole('textbox'))
    await userEvent.fill(screen.getByRole('textbox'), 'unfinished winter draft')
    await userEvent.keyboard('{Escape}')
    await userEvent.click(screen.getByRole('button', {name: 'Browse'}))
    await screen.findByRole('heading', {name: '2024'})
    await act(() => router.navigate(-1))
    await waitFor(() => expect(screen.getByLabelText('Current URL').textContent).toBe('/search/tag%3Awinter'))
    await userEvent.click(await screen.findByRole('textbox'))
    expect((screen.getByRole('textbox') as HTMLInputElement).value).toBe('unfinished winter draft')
    await userEvent.keyboard('{Escape}')
    await act(() => router.navigate(-1))
    await waitFor(() => expect(screen.getByLabelText('Current URL').textContent).toBe('/search/tag%3Asummer'))
    await act(() => router.navigate(-1))
    await waitFor(() => expect(screen.getByLabelText('Current URL').textContent).toBe('/photos'))
    await act(() => router.navigate(-1))
    await screen.findByRole('img', {name: 'Trips/Summer image.jpg'})
    await userEvent.keyboard('{Escape}')
    await waitFor(() => expect(screen.getByLabelText('Current URL').textContent).toBe('/search/tag%3Asummer'))
    await userEvent.click(await screen.findByRole('textbox'))
    expect((screen.getByRole('textbox') as HTMLInputElement).value).toBe('unfinished summer draft')
    expect(screen.getByLabelText('Current URL').textContent).toBe('/search/tag%3Asummer')
  })

  /** Search selection edits matching targets without opening the unfiltered library. */
  it('selects three search matches without losing the query', async () => {
    const matches = ['one', 'two', 'three'].map(id => item({id}))
    worker.use(http.get('*/api/search.json', ({request}) => HttpResponse.json(searchPage(
      new URL(request.url).searchParams.get('q') === 'tag:summer' ? matches : matches.concat(item({id: 'other'}))))))
    renderGallery('/search/tag%3Asummer')
    await findTile('one')
    await userEvent.click(screen.getByRole('button', {name: 'Select photos'}))
    for (const id of ['one', 'two', 'three'])
      await userEvent.click(tile(id)!)
    expect(screen.getByText('3 selected')).toBeTruthy()
    expect(screen.getByLabelText('Current URL').textContent).toBe('/search/tag%3Asummer')
    expect(tile('other')).toBeNull()
  })

  /** Home search offers Select photos, and pressing it starts a selection. */
  it('selects photos in Home search results', async () => {
    renderGallery('/search/tag%3Asummer')
    await findTile('photo-1')
    await userEvent.click(screen.getByRole('button', {name: 'Select photos'}))
    expect(screen.queryByRole('button', {name: 'Select photos'})).toBeNull()
    await userEvent.click(tile('photo-1')!)
    expect(screen.getByText('1 selected')).toBeTruthy()
  })

  /** Focusing the search field must not drop the selection. */
  it('keeps the selection and shows suggestions when the search field gets focus', async () => {
    renderGallery('/search/tag%3Asummer')
    await findTile('photo-1')
    await userEvent.click(screen.getByRole('button', {name: 'Select photos'}))
    await userEvent.click(tile('photo-1')!)
    await userEvent.click(screen.getByRole('button', {name: 'Edit tags'}))
    await screen.findByRole('complementary', {name: 'Edit tags panel'})
    await userEvent.click(screen.getByRole('textbox', {name: 'Search photos, tags, places'}))
    expect(await screen.findByText(/^Describe a photo/)).toBeTruthy()
    expect(screen.getByText('1 selected')).toBeTruthy()
  })

  /** One press on Select photos starts selection even while suggestions are open. */
  it('starts selection with one press while suggestions are open', async () => {
    renderGallery('/search/tag%3Asummer')
    await findTile('photo-1')
    await userEvent.click(screen.getByRole('textbox', {name: 'Search photos, tags, places'}))
    await screen.findByText(/^Describe a photo/)
    await userEvent.click(screen.getByRole('button', {name: 'Select photos'}))
    expect(await screen.findByText('Choose photos')).toBeTruthy()
    expect(screen.queryByText(/^Describe a photo/)).toBeNull()
  })

  /** Phone Clear search keeps the draft and Escape closes the current task first. */
  it('keeps a phone draft after clearing submitted results and closes selection with Escape', async () => {
    await page.viewport(390, 844)
    worker.use(http.get('*/api/search.json', ({request}) => HttpResponse.json(
      {...searchPage(), title: new URL(request.url).searchParams.get('q')})))
    renderGallery('/search/tag%3Asummer')
    expect(screen.getByRole('button', {name: 'Browse'})).toBeTruthy()
    await userEvent.fill(screen.getByRole('textbox'), 'red boat')
    await userEvent.click(screen.getByRole('button', {name: 'Clear search'}))
    await waitFor(() => expect(screen.getByLabelText('Current URL').textContent).toBe('/photos'))
    await userEvent.click(screen.getByRole('button', {name: 'Search'}))
    expect((screen.getByRole('textbox') as HTMLInputElement).value).toBe('red boat')
    await userEvent.keyboard('{Enter}')
    await screen.findByRole('heading', {name: /red boat/})
    await userEvent.keyboard('{Escape}')
    expect(screen.queryByText(/^Describe a photo/)).toBeNull()
    await userEvent.click(await screen.findByRole('button', {name: 'Select photos'}))
    await userEvent.click(await screen.findByRole('button', {name: /^Open /}))
    await userEvent.click(screen.getByRole('button', {name: 'Edit tags'}))
    await userEvent.keyboard('{Escape}')
    expect(screen.queryByRole('complementary')).toBeNull()
    expect(screen.getByText('1 selected')).toBeTruthy()
    await userEvent.keyboard('{Escape}')
    expect(screen.queryByText('1 selected')).toBeNull()
  })

  /** Narrow submitted search and selection keep all current actions inside the viewport. */
  it('contains submitted search and selection controls at 320 pixels', async () => {
    await page.viewport(320, 844)
    renderGallery('/')
    await userEvent.click(screen.getByRole('button', {name: 'Search'}))
    await userEvent.fill(screen.getByRole('textbox'), 'tag:summer')
    await userEvent.keyboard('{Enter}')
    await screen.findByRole('button', {name: 'Browse'})
    const contained = () => {
      for (const button of document.querySelectorAll<HTMLElement>('.gallery-bar button')) {
        const box = button.getBoundingClientRect()
        expect(box.left).toBeGreaterThanOrEqual(0)
        expect(box.right).toBeLessThanOrEqual(320)
      }
      expect(document.documentElement.scrollWidth).toBeLessThanOrEqual(320)
    }
    expect(screen.queryByRole('button', {name: 'Return'})).toBeNull()
    expect(screen.getByRole('button', {name: 'Browse'})).toBeTruthy()
    contained()
    await page.screenshot({path: '.vitest/attachments/reveries-v1-search-320.png'})
    await userEvent.click(screen.getByRole('button', {name: 'Select photos'}))
    await userEvent.click(await screen.findByRole('button', {name: /^Open /}))
    contained()
    await page.screenshot({path: '.vitest/attachments/reveries-v1-selection-320.png'})
  })

  /** Empty results clear to Photos while keeping the submitted draft. */
  it('clears an empty search to Photos without replacing its draft', async () => {
    worker.use(http.get('*/api/search.json', ({request}) => HttpResponse.json(searchPage(
      new URL(request.url).searchParams.get('q') ? [] : [item()]))))
    renderGallery('/search/tag%3Amissing')
    await userEvent.click(await screen.findByRole('button', {name: 'Clear search'}))
    await waitFor(() => expect(screen.getByLabelText('Current URL').textContent).toBe('/photos'))
    await userEvent.click(screen.getByRole('button', {name: 'Search'}))
    expect((screen.getByRole('textbox') as HTMLInputElement).value).toBe('tag:missing')
  })

  /** Suggestions skip empty rows, show folders as cover cards and other rows as one-line chips. */
  it('shows folder cards and one-line chips without empty suggestions', async () => {
    worker.use(http.get('*/api/suggest.json', () => HttpResponse.json({...suggested,
      tags: [{name: 'summer', query: 'tag:summer', count: 3}, {name: 'gone', query: 'tag:gone', count: 0}],
      directories: [{path: 'Trips/Summer', name: 'Summer', query: 'path:"Trips/Summer"', count: 2, cover: 'a.jpg'}]})))
    renderGallery('/')
    await userEvent.click(screen.getByRole('button', {name: 'Search'}))
    expect(screen.getByRole('textbox').getAttribute('placeholder')).toBe('Try beach or 2024')
    const folder = await screen.findByRole('link', {name: 'Trips/Summer'})
    expect(folder.textContent).toBe('Summer 2 photos')
    expect(folder.closest('.group-rail')).toBeTruthy()
    const chip = screen.getByRole('button', {name: 'summer'})
    expect(chip.textContent).toBe('summer 3')
    expect(chip.getBoundingClientRect().height).toBe(44)
    expect(screen.queryByRole('button', {name: 'gone'})).toBeNull()
    expect(screen.queryByRole('button', {name: 'Videos'})).toBeNull()
    await userEvent.click(folder)
    await waitFor(() => expect(screen.getByLabelText('Current URL').textContent)
      .toBe(`/search/${encodeURIComponent('path:"Trips/Summer"')}`))
  })

  /** Results keep the input and count; no match hides selection and offers Edit search. */
  it('keeps the input on results and edits a search without matches', async () => {
    worker.use(http.get('*/api/search.json', ({request}) => {
      const missing = new URL(request.url).searchParams.get('q') === 'tag:missing'
      return HttpResponse.json({...searchPage(missing ? [] : [item({id: 'a'}), item({id: 'b'})]),
        title: missing ? 'Tag missing' : 'Tag summer'})
    }))
    renderGallery('/search/tag%3Asummer')
    await findTile('a')
    expect(screen.getByText('2 photos')).toBeTruthy()
    expect((screen.getByRole('textbox') as HTMLInputElement).value).toBe('tag:summer')
    expect(screen.getByRole('button', {name: 'Select photos'})).toBeTruthy()
    await userEvent.fill(screen.getByRole('textbox'), 'tag:missing')
    await userEvent.keyboard('{Enter}')
    await screen.findByText('No photos found.')
    expect((screen.getByRole('textbox') as HTMLInputElement).value).toBe('tag:missing')
    expect(screen.queryByRole('button', {name: 'Select photos'})).toBeNull()
    expect(screen.queryByText('0 photos')).toBeNull()
    await userEvent.click(screen.getByRole('button', {name: 'Edit search'}))
    expect(document.activeElement).toBe(screen.getByRole('textbox'))
    expect(screen.getByText(/^Describe a photo/)).toBeTruthy()
    await userEvent.click(screen.getByRole('heading', {name: 'Tag missing'}))
    expect(screen.queryByText(/^Describe a photo/)).toBeNull()
  })

  /** A late year restores its group key; deleted group anchors retry only within that section. */
  it.each([false, true])('restores the tenth year after deleted anchors (whole year removed: %s)', async removeYear => {
    let removed = false
    const requests: URLSearchParams[] = []
    worker.use(http.get('*/api/suggest.json', ({request}) => {
      const params = new URL(request.url).searchParams
      requests.push(params)
      const base = {offset: 0, limit: 48, scope: '', category: 'years', count: 100,
        categories: [], sections: [], groups: []}
      if (params.get('browse') === 'home') return HttpResponse.json({...base, level: 'home',
        categories: [{key: 'years', title: 'Years', count: 12, query: ''}]})
      if (removed && params.has('around')) return new HttpResponse('deleted anchor', {status: 404})
      if (!params.has('section')) {
        const offset = Number(params.get('offset'))
        return HttpResponse.json({...base, offset, level: 'sections', total: 100,
          sections: Array.from({length: 100}, (_, index) => String(2024 - index))
            .filter(year => !(removed && removeYear && year === '2015')).slice(offset, offset + 48)
            .map(year => ({key: year, title: year, count: 1, query: `year:${year}`}))})
      }
      const year = params.get('section')!
      return HttpResponse.json({...base, level: 'groups', total: 1, groups: [{
        key: `tag:${year}:${removed ? 'replacement' : 'original'}`, kind: 'tag',
        title: `Album ${year}${removed ? ' replacement' : ''}`, count: 1,
        query: `year:${year} tag:album`, covers: [item()]}]})
    }))
    const {router} = renderGallery('/browse/years')
    await screen.findByRole('heading', {name: '2015'})
    const years = document.querySelector<HTMLElement>('.year-sections')!
    const section = document.querySelector<HTMLElement>('[data-section="2015"]')!
    act(() => { years.scrollTop += section.getBoundingClientRect().top - years.getBoundingClientRect().top;
      fireEvent.scroll(years) })
    await userEvent.click(await screen.findByRole('link', {name: /Album 2015 /}))
    removed = true
    await act(() => router.navigate(-1))
    const replacement = await screen.findByRole('link', {name: removeYear ? /Album 2014 replacement/ : /Album 2015 replacement/})
    await waitFor(() => expect(document.activeElement).toBe(replacement))
    expect(requests.some(params => params.get('around') === '2015')).toBe(true)
    expect(requests.some(params => params.get('browse') === 'years' && !params.has('section') &&
      params.get('offset') === '9' && !params.has('around'))).toBe(true)
    expect(requests.some(params => !params.has('section') && params.get('offset') === '52')).toBe(false)
    if (!removeYear) {
      expect(requests.some(params => params.get('around') === 'tag:2015:original')).toBe(true)
      expect(requests.some(params => params.get('section') === '2015' && !params.has('around'))).toBe(true)
    }
    expect(screen.queryByRole('alert')).toBeNull()
  })

  /** Reload retains focused groups and reordered years; the new first group clamps at the rail edge. */
  it.each([[false, false], [true, false], [false, true]])(
    'retains scoped browse anchors on reload (year reordered: %s, second visible group: %s)', async (moveYear, second) => {
    await page.viewport(1000, 700)
    class Source {
      static current: Source
      onmessage: ((event: {data: string}) => void) | null = null
      constructor() { Source.current = this }
      close() {}
    }
    vi.stubGlobal('EventSource', Source)
    window.__homeGallery = {}
    let moved = false
    const requests: URLSearchParams[] = []
    const year = moveYear ? '1944' : '2024'
    const stable = `tag:${year}:80`
    worker.use(http.get('*/api/suggest.json', async ({request}) => {
      const params = new URL(request.url).searchParams
      requests.push(params)
      const base = {scope: 'tag:visible', category: 'albums', offset: 0, limit: 48,
        count: 200, categories: [], sections: [], groups: []}
      if (params.get('browse') === 'home') return HttpResponse.json({...base, level: 'home',
        categories: [{key: 'albums', title: 'Albums', count: 200, query: ''}]})
      if (moved) await delay(100)
      if (!params.has('section')) {
        const years = Array.from({length: 100}, (_, index) => String(2024 - index))
        if (moved && moveYear) { years.splice(80, 1); years.unshift(year) }
        const rank = params.has('around') ? years.indexOf(params.get('around')!) : Number(params.get('offset'))
        const offset = Math.max(0, rank)
        return HttpResponse.json({...base, offset, level: 'sections', total: 100,
          sections: years.slice(offset, offset + 48).map(key => ({key, title: key,
            count: moved ? 203 : 200, query: `tag:visible year:${key}`}))})
      }
      const section = params.get('section')!
      const ids = Array.from({length: 200}, (_, index) => index)
      if (moved && section === year) { ids.splice(80, 1); ids.unshift(80) }
      const rank = params.has('around')
        ? ids.findIndex(id => `tag:${section}:${id}` === params.get('around')) : Number(params.get('offset'))
      const offset = Math.max(0, rank)
      return HttpResponse.json({...base, offset, level: 'groups', total: 200,
        groups: ids.slice(offset, offset + 48).map(id => ({key: `tag:${section}:${id}`, kind: 'tag',
          title: `Group ${section} ${id}`, count: moved && id === 80 ? 9 : 7,
          query: `tag:visible year:${section} tag:album${id}`, covers: [item({id: `cover-${id}`,
            previews: [moved ? 'image-preview-1920.jpg' : 'image-preview-1024.jpg']})]}))})
    }))
    renderGallery('/browse/albums?q=tag%3Avisible')
    if (moveYear) {
      await userEvent.click(await screen.findByRole('button', {name: 'Next years'}))
      await screen.findByRole('heading', {name: year})
      const scroll = document.querySelector<HTMLElement>('.year-sections')!
      const section = document.querySelector<HTMLElement>(`[data-section="${year}"]`)!
      act(() => { scroll.scrollTop += section.getBoundingClientRect().top - scroll.getBoundingClientRect().top;
        fireEvent.scroll(scroll) })
    }
    const rail = await screen.findByLabelText(`${year} groups`)
    await screen.findByRole('link', {name: new RegExp(`Group ${year} 0 `)})
    act(() => { rail.scrollLeft = (second ? 79 : 80) * 276; fireEvent.scroll(rail) })
    const card = await screen.findByRole('link', {name: new RegExp(`Group ${year} 80 `)})
    card.focus({preventScroll: true})
    const before = card.getBoundingClientRect()
    moved = true
    act(() => Source.current.onmessage!({data: JSON.stringify({type: 'server', action: 'databaseReloaded'})}))
    if (moveYear) await waitFor(() => {
      expect(requests.some(params => !params.has('section') && params.get('around') === year)).toBe(true)
      expect(document.querySelector<HTMLElement>('.year-sections')?.dataset.offset).toBe('0')
    }, {timeout: 3000})
    await waitFor(() => {
      const current = screen.getByRole('link', {name: new RegExp(`Group ${year} 80 Tag · 9`)})
      expect(document.activeElement).toBe(current)
      expect(Math.round(current.getBoundingClientRect().left)).toBe(Math.round(second ? rail.getBoundingClientRect().left : before.left))
      expect(Math.round(current.getBoundingClientRect().top)).toBe(Math.round(before.top))
      expect(current.closest('.year-section')?.querySelector('.rail-heading span')?.textContent)
        .toBe('203 photos')
      expect(current.getAttribute('href')).toBe(`/photos?q=tag%3Avisible+year%3A${year}+tag%3Aalbum80`)
      expect(current.querySelector('img')?.getAttribute('src')).toContain('image-preview-1920.jpg')
    }, {timeout: 3000})
    expect(requests.some(params => params.get('section') === year && params.get('around') === stable)).toBe(true)
    if (moveYear) expect(requests.some(params => !params.has('section') && params.get('around') === year)).toBe(true)
    expect(requests.filter(params => params.get('browse') !== 'home').every(params =>
      params.get('q') === 'tag:visible' && params.get('limit') === '48')).toBe(true)
    expect(document.querySelectorAll('[data-group]').length).toBeLessThanOrEqual(8 * 48)
    expect(requests.length).toBeLessThan(40)
  })

  /** A delayed page follows the latest native scroll position rather than the request's start. */
  it('keeps continued rail movement while a page response is delayed', async () => {
    await page.viewport(1000, 700)
    let release: (() => void) | undefined
    const offsets: number[] = []
    worker.use(http.get('*/api/suggest.json', async ({request}) => {
      const params = new URL(request.url).searchParams
      if (params.get('browse') === 'home') return HttpResponse.json({categories:
        [{key: 'albums', title: 'Albums', count: 200, query: ''}], level: 'home'})
      if (!params.has('section')) return HttpResponse.json({sections:
        [{key: '2024', title: '2024', count: 200, query: 'year:2024'}], total: 1})
      const offset = Number(params.get('offset'))
      if (params.get('browse') === 'albums') {
        offsets.push(offset)
        if (offset && !release) await new Promise<void>(resolve => { release = resolve })
      }
      return HttpResponse.json({offset, total: 200, groups: Array.from({length: Math.min(48, 200 - offset)},
        (_, index) => ({key: `tag:${offset + index}`, kind: 'tag', title: `Album ${offset + index}`,
          count: 1, query: `year:2024 tag:${offset + index}`, covers: [item()]}))})
    }))
    renderGallery('/browse/albums')
    await screen.findByRole('link', {name: /Album 0 /})
    const rail = screen.getByLabelText('2024 groups')
    act(() => { rail.scrollLeft = 60 * 276; fireEvent.scroll(rail) })
    await waitFor(() => expect(release).toBeTypeOf('function'))
    act(() => { rail.scrollLeft = 80 * 276; fireEvent.scroll(rail) })
    act(() => release!())
    await screen.findByRole('link', {name: /Album 80 /})
    await waitFor(() => expect(rail.scrollLeft).toBeGreaterThan(79 * 276))
    expect(offsets.filter(offset => offset > 0)).toHaveLength(1)
  })

  /** A distant scrollbar jump stays bounded and preserves the last group across narrow and wide layouts. */
  it('pages a distant group without loading all preceding cards', async () => {
    await page.viewport(320, 844)
    const offsets: number[] = []
    worker.use(http.get('*/api/suggest.json', ({request}) => {
      const params = new URL(request.url).searchParams
      if (params.get('browse') === 'home') return HttpResponse.json({categories:
        [{key: 'albums', title: 'Albums', count: 1201, query: ''}], level: 'home'})
      if (!params.has('section')) return HttpResponse.json({sections:
        [{key: '2024', title: '2024', count: 1201, query: 'year:2024'}], total: 1})
      const offset = Number(params.get('offset'))
      if (params.get('browse') === 'albums') offsets.push(offset)
      return HttpResponse.json({offset, total: 1201, groups: Array.from({length: Math.min(48, 1201 - offset)},
        (_, index) => ({key: `tag:${offset + index}`, kind: 'tag', title: `Album ${offset + index}`,
          count: 1, query: `year:2024 tag:${offset + index}`, covers: [item()]}))})
    }))
    renderGallery('/browse/albums')
    await screen.findByRole('link', {name: /Album 0 /})
    const rail = screen.getByLabelText('2024 groups')
    act(() => { rail.scrollLeft = rail.scrollWidth - rail.clientWidth; fireEvent.scroll(rail) })
    const last = await screen.findByRole('link', {name: /Album 1200 /})
    await waitFor(() => {
      expect(last.getBoundingClientRect().left).toBeGreaterThanOrEqual(rail.getBoundingClientRect().left - 2)
      expect(last.getBoundingClientRect().right).toBeLessThanOrEqual(rail.getBoundingClientRect().right + 2)
    })
    expect(offsets.length, JSON.stringify(offsets)).toBeLessThan(4)
    expect(document.querySelectorAll('.group-card').length).toBeLessThanOrEqual(48)
    for (const width of [390, 320]) {
      await page.viewport(width, 844)
      await waitFor(() => {
        const current = screen.getByRole('link', {name: /Album 1200 /})
        const bounds = current.getBoundingClientRect()
        const first = rail.querySelector<HTMLElement>('[data-group]')!
        const space = rail.querySelector<HTMLElement>('.rail-space')!
        const tail = rail.lastElementChild!.getBoundingClientRect()
        const stride = parseFloat(space.style.width) / Number(first.dataset.offset)
        expect(window.innerWidth).toBe(width)
        expect(Math.abs(bounds.width - (width - 32) * .82)).toBeLessThanOrEqual(1)
        expect(Number(first.dataset.offset)).toBeGreaterThan(1000)
        expect(Math.abs(stride - (bounds.width + 12))).toBeLessThanOrEqual(1)
        expect(Math.abs(space.getBoundingClientRect().width - parseFloat(space.style.width)))
          .toBeLessThanOrEqual(2)
        expect(Math.abs(rail.scrollWidth -
          (tail.right - rail.getBoundingClientRect().left + rail.scrollLeft))).toBeLessThanOrEqual(2)
        expect(Math.abs(rail.scrollWidth - rail.clientWidth - rail.scrollLeft)).toBeLessThanOrEqual(2)
        expect(bounds.left).toBeGreaterThanOrEqual(rail.getBoundingClientRect().left - 2)
        expect(bounds.right).toBeLessThanOrEqual(rail.getBoundingClientRect().right + 2)
        expect(document.querySelectorAll('.group-card').length).toBeLessThanOrEqual(48)
      })
    }
  })
})

it('merges two selected people and undoes the merge on the merged person', async () => {
  window.__homeGallery = {user: {username: 'alice'}}
  const writes: string[] = []
  worker.use(
    http.get('*/api/suggest.json', ({request}) => {
      const params = new URL(request.url).searchParams
      if (params.get('browse') === 'home') return HttpResponse.json({
        categories: [{key: 'people', title: 'People', count: 6, query: ''}]})
      if (params.get('browse') !== 'people') return HttpResponse.json(suggested)
      expect(params.get('section')).toBe('all')
      const cards = writes.length === 1 ? [['person:stored-id', 'Anna']]
        : [['person:person/anna', 'Anna'], ['face:seed.0', 'Unnamed person']]
      return HttpResponse.json({offset: 0, total: cards.length,
        merges: writes.length === 1 ? [{id: 'stored-id', title: 'Anna + Unnamed person'}] : [],
        groups: cards.map(([key, title]) => ({key, title, kind: 'person', count: 3, covers: [],
          query: key === 'person:stored-id' ? key : 'year:2024'}))})
    }),
    http.post('*/api/people/merge', async ({request}) => {
      writes.push(await request.text())
      return new HttpResponse(null, {status: 204})
    }),
  )
  renderGallery('/browse/people')
  await userEvent.click(await screen.findByRole('button', {name: 'Merge people'}))
  await userEvent.click(await screen.findByRole('button', {name: /Anna 3 photos/}))
  expect(screen.getByText('1 of 2')).toBeTruthy()
  await userEvent.click(await screen.findByRole('button', {name: /Unnamed person 3 photos/}))
  await userEvent.click(screen.getByRole('button', {name: 'Merge'}))
  // The merged card needs no Undo row above the grid; its page has it.
  await userEvent.click(await screen.findByRole('link', {name: /Anna 3 photos/}))
  expect(screen.queryByRole('button', {name: /Undo merge/})).toBeNull()
  await menuAction('Undo merge')
  await waitFor(() => expect(writes).toEqual([
    'left=person%3Aperson%2Fanna&right=face%3Aseed.0', 'undo=stored-id',
  ]))
  expect(await screen.findByRole('link', {name: /Unnamed person/})).toBeTruthy()
})

it('offers the undo of a merge that no card shows', async () => {
  window.__homeGallery = {user: {username: 'alice'}}
  worker.use(http.get('*/api/suggest.json', () => HttpResponse.json({offset: 0, total: 0, groups: [],
    categories: [{key: 'people', title: 'People', count: 0, query: ''}],
    merges: [{id: 'stored-id', title: 'Anna + Unnamed person'}]})))
  renderGallery('/browse/people')
  expect(await screen.findByRole('button', {name: 'Undo merge · Anna + Unnamed person'})).toBeTruthy()
})

describe('menu and suggestions', () => {
  it('closes suggestions when Settings opens', async () => {
    window.__homeGallery = {}
    renderGallery('/')
    await userEvent.click(await screen.findByRole('button', {name: 'Search'}))
    await screen.findByText(/^Describe a photo/)
    await userEvent.click(screen.getByRole('button', {name: 'Settings'}))
    expect(await screen.findByRole('group', {name: 'Settings'})).toBeTruthy()
    expect(screen.queryByText(/^Describe a photo/)).toBeNull()
  })
})

/** Similar is one lane per moment; a photo opens inside its lane and Back returns. */
describe('similar lanes', () => {
  function lanes() {
    const requests: URLSearchParams[] = []
    window.__homeGallery = {}
    worker.use(http.get('*/api/suggest.json', ({request}) => {
      const params = new URL(request.url).searchParams
      if (params.get('browse') !== 'similar:seed') return HttpResponse.json(params.get('browse') === 'home'
        ? {categories: []} : suggested)
      requests.push(params)
      const section = params.get('section')
      if (!section) return HttpResponse.json({offset: 0, total: 2, note: 'No other photos here.', sections: [
        {key: 'seed', title: 'Trips', count: 30, query: 'path:"Trips"'},
        {key: 'other', title: '1 June 2024', count: 1, query: 'year:2024 month:06 day:01'},
      ]})
      return HttpResponse.json({offset: 0, total: 1, groups: [{key: section, kind: 'photo',
        title: section === 'seed' ? 'Trips' : '1 June 2024', count: 1,
        query: section === 'seed' ? 'path:"Trips"' : 'year:2024 month:06 day:01',
        covers: [item({id: section})]}]})
    }))
    return requests
  }

  it('shows lanes, opens a photo with its lane and returns to it', async () => {
    const requests = lanes()
    const {router} = renderGallery('/similar/seed?q=tag%3Aold')
    expect(await screen.findByRole('heading', {name: 'Trips'})).toBeTruthy()
    expect(screen.getByRole('heading', {name: '1 June 2024'})).toBeTruthy()
    expect(screen.getByText('Similar photos')).toBeTruthy()
    expect(screen.getByText('No other photos here.')).toBeTruthy()
    expect(screen.queryByRole('navigation', {name: 'Photo categories'})).toBeNull()
    expect(screen.getByRole('link', {name: 'Open all 30 from Trips'}).getAttribute('href'))
      .toMatch(/\/photos\?q=path%3A%22Trips%22$/)
    expect(requests[0].get('q')).toBe('tag:old')
    const photo = await screen.findByRole('link', {name: 'Open photo 1 from 1 June 2024'})
    await userEvent.click(photo)
    await waitFor(() => expect(screen.getByLabelText('Current URL').textContent)
      .toBe('/view/other?q=year%3A2024+month%3A06+day%3A01'))
    await act(() => router.navigate(-1))
    await waitFor(() => expect(document.activeElement?.getAttribute('aria-label'))
      .toBe('Open photo 1 from 1 June 2024'))
  })

  it('says that a gone photo is not found, without Retry', async () => {
    lanes()
    worker.use(http.get('*/api/suggest.json', ({request}) =>
      new URL(request.url).searchParams.get('browse') === 'home' ? HttpResponse.json({categories: []})
        : HttpResponse.json({error: {code: 404, message: 'entry not found'}}, {status: 404})))
    renderGallery('/similar/gone')
    expect((await screen.findByText('Photo not found.')).getAttribute('role')).toBe('alert')
    expect(screen.queryByRole('button', {name: 'Retry'})).toBeNull()
  })

  it('opens the similar photos as a flat list', async () => {
    lanes()
    renderGallery('/similar/seed?q=tag%3Aold')
    await userEvent.click(await screen.findByRole('button', {name: 'Show as list'}))
    await waitFor(() => expect(screen.getByLabelText('Current URL').textContent).toBe('/photos?q=similar%3Aseed+tag%3Aold'))
    expect(await screen.findByRole('combobox', {name: 'Sort by'})).toBeTruthy()
  })
})

/** Browse asks for the browser's day and shows the row the server answers. */
describe('on this day', () => {
  it('sends the local date for the years of Browse only', async () => {
    window.__homeGallery = {}
    vi.useFakeTimers({toFake: ['Date'], now: new Date(2028, 1, 29, 23, 30)})
    const days: (string | null)[] = []
    worker.use(http.get('*/api/suggest.json', ({request}) => {
      const params = new URL(request.url).searchParams
      if (params.get('browse') === 'home') return HttpResponse.json({
        categories: [{key: 'years', title: 'Years', count: 1, query: ''}]})
      if (params.get('browse') !== 'years') return HttpResponse.json(suggested)
      if (params.has('section')) return HttpResponse.json({offset: 0, total: 1, groups: [{key: 'day:2024',
        kind: 'day', title: '2024', count: 2, query: 'year:2024 month:02 day:29', covers: []}]})
      days.push(params.get('day'))
      return HttpResponse.json({offset: 0, total: 1, sections: [
        {key: 'day:2028-02-29', title: 'On this day', count: 2, query: ''}]})
    }))
    renderGallery('/browse/years')
    expect(await screen.findByRole('heading', {name: 'On this day'})).toBeTruthy()
    const card = await screen.findByRole('link', {name: /2024 2 photos/})
    expect(card.getAttribute('href')).toMatch(/\/photos\?q=year%3A2024\+month%3A02\+day%3A29$/)
    expect(days).toEqual(['2028-02-29'])
    vi.useRealTimers()
  })
})

/** An album of a user's own tag reads by its name and the user's. */
it('names the album cards of tags as people say them', async () => {
  const card = (tag: string) => ({key: `tag:${tag}`, kind: 'tag', title: tag, count: 1, query: `tag:"${tag}"`, covers: []})
  worker.use(http.get('*/api/suggest.json', ({request}) => {
    const params = new URL(request.url).searchParams
    if (params.get('browse') === 'home') return HttpResponse.json({
      categories: [{key: 'albums', title: 'Albums', count: 3, query: ''}]})
    if (params.get('browse') !== 'albums') return HttpResponse.json(suggested)
    if (!params.has('section')) return HttpResponse.json({offset: 0, total: 1,
      sections: [{key: '2024', title: '2024', count: 3, query: ''}]})
    return HttpResponse.json({offset: 0, total: 3, groups: ['@babi/Zahrada', 'Jaro', '@babi/Jaro'].map(card)})
  }))
  renderGallery('/browse/albums')
  for (const name of [/^Zahrada · babi Tag/, /^Jaro Tag/, /^Jaro · babi Tag/])
    expect(await screen.findByRole('link', {name})).toBeTruthy()
})

it('explains an empty People page and offers no merge', async () => {
  window.__homeGallery = {user: {username: 'alice'}}
  worker.use(http.get('*/api/suggest.json', () => HttpResponse.json({offset: 0, total: 1,
    categories: [{key: 'people', title: 'People', count: 700, query: ''}],
    groups: [{key: 'object:person', title: 'Photos with people', kind: 'object', count: 700,
      query: 'object:person', covers: []}]})))
  renderGallery('/browse/people')
  expect(await screen.findByText(/A person appears after three photos/)).toBeTruthy()
  expect(screen.queryByRole('button', {name: 'Merge people'})).toBeNull()
})

it('shows a cover for a named person without a found face', async () => {
  window.__homeGallery = {}
  worker.use(http.get('*/api/suggest.json', () => HttpResponse.json({offset: 0, total: 1,
    categories: [{key: 'people', title: 'People', count: 2, query: ''}],
    groups: [{key: 'person:person/demo', title: 'Demo', kind: 'person', count: 2, query: 'tag:"person/Demo"',
      covers: [{id: 'one', type: 'image', width: 4, height: 3, previews: ['a-image-preview-320.jpg']}]}]})))
  renderGallery('/browse/people')
  const card = await screen.findByRole('link', {name: /Demo/})
  expect(card.querySelector('img')!.getAttribute('src')).toMatch(/files\/a-image-preview-320\.jpg$/)
})
