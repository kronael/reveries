/** Routed components submit server queries and keep selection and tag writes in memory. */
import { act, render, screen, waitFor, within } from '@testing-library/react'
import { delay, http, HttpResponse } from 'msw'
import { describe, expect, it, vi } from 'vitest'
import { page, userEvent } from 'vitest/browser'
import { worker } from './test/server'
import { AppContextProvider } from './AppContext'
import { AppRoutes } from './AppRoutes'
import { item, searchPage, suggested } from './test/fixtures'
import { findTile, renderGallery, menuAction, tile } from './test/gallery'
import type { TagEvent } from './api/models'

function seed() {
  window.__homeGallery = {searchQuery: '',
    searchPage: searchPage([item({id: 'one'}), item({id: 'two', tags: []})])}
}

function zipForm() {
  const form = document.querySelector<HTMLFormElement>('form[action="api/zip"]')!
  const {value: password} = screen.getByRole<HTMLInputElement>('textbox', {name: 'Password'})
  return {method: form.method, action: form.getAttribute('action'), password, fields: Object.fromEntries(new FormData(form))}
}

describe('gallery routes', () => {
  it('shows what a search could not do', async () => {
    worker.use(http.get('*/api/search.json', () => HttpResponse.json(
      {...searchPage(), title: 'Results for “sea”', notice: 'Description search is unavailable.'})))
    renderGallery('/search/sea')
    expect(await screen.findByText('Description search is unavailable.')).toBeTruthy()
  })

  it('shows the earlier search in its input again after Back', async () => {
    const {router} = renderGallery('/search/sea')
    const input = await screen.findByRole<HTMLInputElement>('textbox')
    await userEvent.fill(input, 'alps')
    await userEvent.keyboard('{Enter}')
    await waitFor(() => expect(screen.getByLabelText('Current URL').textContent).toBe('/search/alps'))
    await act(() => router.navigate(-1))
    await waitFor(() => expect(screen.getByRole<HTMLInputElement>('textbox').value).toBe('sea'))
  })

  it('changes the Photos order through the URL and restores it with Back', async () => {
    seed()
    const orders: string[] = []
    worker.use(http.get('*/api/search.json', async ({request}) => {
      const params = new URL(request.url).searchParams
      const query = params.get('q')!
      orders.push(query)
      expect(params.get('offset')).toBe('0')
      await delay(100)
      return HttpResponse.json({...searchPage([item({id: 'two'}), item({id: 'one'})]),
        orderBy: query ? {start: 0, key: 'filename', direction: 'desc'} : undefined})
    }))
    const {router} = renderGallery('/photos')
    const sort = screen.getByRole<HTMLSelectElement>('combobox', {name: 'Sort by'})
    expect(sort.value).toBe('')
    expect(within(sort).getByRole('option', {name: 'Date added · Newest first'})).toHaveProperty('value', 'ctime desc')
    await userEvent.selectOptions(sort, 'filename desc')
    expect(sort.disabled).toBe(true)
    await waitFor(() => expect(sort.disabled).toBe(false))
    expect(sort.value).toBe('filename desc')
    expect(document.querySelector('[data-photo]')?.getAttribute('data-photo')).toBe('two')
    await userEvent.selectOptions(sort, '')
    await waitFor(() => expect(orders.at(-1)).toBe(''))
    await act(() => router.navigate(-1))
    await waitFor(() => expect(sort.value).toBe('filename desc'))
  })

  it.each(['/search/', '/?q='])('replaces only the authored clause on a Search reload at %s', async path => {
    seed()
    const filter = '  tag:"😀 order by date"'
    const custom = `${filter} order by width asc`
    worker.use(http.get('*/api/search.json', ({request}) => {
      const query = new URL(request.url).searchParams.get('q')!
      const orderBy = query === custom ? {start: filter.length + 1} :
        query === filter ? undefined : {start: filter.length + 1, key: 'ctime', direction: 'asc'}
      return HttpResponse.json({...searchPage([]), orderBy})
    }))
    renderGallery(path + encodeURIComponent(custom))
    const sort = screen.getByRole<HTMLSelectElement>('combobox', {name: 'Sort by'})
    await waitFor(() => expect(sort.value).toBe('custom'))
    await userEvent.selectOptions(sort, 'ctime asc')
    await waitFor(() => expect(sort.value).toBe('ctime asc'))
    const url = screen.getByLabelText('Current URL')
    expect(decodeURIComponent(url.textContent!.slice('/search/'.length))).toBe(`${filter} order by ctime asc`)
    await userEvent.selectOptions(sort, '')
    await waitFor(() => expect(sort.value).toBe(''))
    expect(decodeURIComponent(url.textContent!.slice('/search/'.length))).toBe(filter)
  })

  it('omits Sort by for an album share session on Photos', () => {
    seed()
    window.__homeGallery!.shareSession = true
    renderGallery('/photos')
    expect(screen.queryByRole('combobox', {name: 'Sort by'})).toBeNull()
  })

  it.each([['/', true], ['/photos', false], ['/search/tag%3Asummer', false]] as const)(
    'shows the signed-in footer on %s only when expected', (path, footer) => {
      seed()
      window.__homeGallery!.user = {username: 'alice', name: 'Alice'}
      renderGallery(path)
      expect(!!screen.queryByRole('contentinfo')).toBe(footer)
    })

  it.each(['/', '/browse/albums', '/view/one', '/play'])(
    'omits Sort by on %s', path => {
      seed()
      renderGallery(path)
      expect(screen.queryByRole('combobox', {name: 'Sort by'})).toBeNull()
    })

  it.each([['Anna, Petr!', 'Anna Petr'], ['Nevěsta & svatba-2023', 'Nevěsta svatba-2023'],
    ['tag:sea, or', 'tag:sea, or'], ['boat, (blue', 'boat blue'],
    ['(cat or dog) beach', '(cat or dog) beach'],
    ['IMG_1234.jpg', 'IMG_1234.jpg']])('searches %s as %s', async (typed, query) => {
    seed()
    renderGallery('/')
    await userEvent.click(await screen.findByRole('button', {name: 'Search'}))
    await userEvent.fill(await screen.findByRole('textbox', {name: 'Search photos, tags, places'}), typed)
    await userEvent.keyboard('{Enter}')
    await waitFor(() => expect(screen.getByLabelText('Current URL').textContent).toBe(`/search/${encodeURIComponent(query)}`))
  })

  it('loads Leaflet only when the map opens', async () => {
    seed()
    performance.clearResourceTimings()
    performance.setResourceTimingBufferSize(1000)
    const leaflet = () => performance.getEntriesByType('resource').some(resource => resource.name.includes('leaflet'))
    const {router} = renderGallery('/')
    await screen.findByRole('button', {name: 'Search'})
    expect(leaflet()).toBe(false)
    await act(() => router.navigate('/map'))
    await waitFor(() => expect(document.querySelector('.leaflet-container')).not.toBeNull())
    expect(leaflet()).toBe(true)
  })

  /** Naming a face list sends one tag event for all loaded photos and closes Actions. */
  it('names a person from the list Actions', async () => {
    seed()
    window.__homeGallery!.searchQuery = 'face:abc.0'
    window.__homeGallery!.searchPage!.nameable = true
    const prompt = vi.spyOn(window, 'prompt').mockReturnValue(' Anna ')
    const events: TagEvent[] = []
    worker.use(http.post('*/api/events', async ({request}) => {
      events.push(await request.json() as TagEvent)
      return new HttpResponse(null, {status: 201})
    }), http.get('*/api/search.json', ({request}) => HttpResponse.json(
      new URL(request.url).searchParams.get('q') === 'face:abc.0' ? window.__homeGallery!.searchPage : searchPage([]))))
    renderGallery('/photos?q=face%3Aabc.0')
    await menuAction('Name this person')
    await waitFor(() => expect(events).toHaveLength(1))
    expect(prompt).toHaveBeenCalledWith('Name this person', '')
    expect(events[0]).toEqual({type: 'userAction',
      id: expect.stringMatching(/^[0-9a-f]{8}-[0-9a-f]{4}-4[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$/),
      targetIds: ['one', 'two'], actions: [{action: 'addTag', value: 'person/Anna'}]})
    expect(screen.getByRole('button', {name: 'Actions'}).getAttribute('aria-expanded')).toBe('false')
  })

  /** A rename reaches every photo of the person, also those not loaded, in one event. */
  it('renames a person on all their photos', async () => {
    seed()
    const query = 'tag:"person/Ana"'
    window.__homeGallery!.searchQuery = query
    Object.assign(window.__homeGallery!.searchPage!, {total: 1001, title: 'Ana', name: 'Ana', nameable: true})
    const photo = (number: number) => item({id: `photo-${number}`, tags: number ? ['person/Ana'] : ['person/ana', 'sun']})
    const events: TagEvent[] = []
    worker.use(http.get('*/api/search.json', ({request}) => {
      const params = new URL(request.url).searchParams
      if (params.get('q') !== query) return HttpResponse.json(searchPage([]))
      const offset = Number(params.get('offset'))
      const limit = Number(params.get('limit'))
      return HttpResponse.json({...searchPage(Array.from({length: Math.min(limit, 1001 - offset)},
        (_, index) => photo(offset + index))), offset, total: 1001, title: 'Ana', name: 'Ana', nameable: true})
    }), http.post('*/api/events', async ({request}) => {
      events.push(await request.json() as TagEvent)
      return new HttpResponse(null, {status: 201})
    }))
    const prompt = vi.spyOn(window, 'prompt').mockReturnValue('Anna "A"')
    renderGallery(`/photos?${new URLSearchParams({q: query})}`)
    const title = await screen.findByTitle('Rename')
    act(() => title.click())
    await waitFor(() => expect(events).toHaveLength(1))
    expect(prompt).toHaveBeenCalledWith('Name this person', 'Ana')
    expect(events[0].targetIds).toHaveLength(1001)
    expect(events[0].actions).toEqual([{action: 'removeTag', value: 'person/ana'},
      {action: 'removeTag', value: 'person/Ana'}, {action: 'addTag', value: 'person/Anna "A"'}])
    await waitFor(() => expect(new URL(screen.getByLabelText('Current URL').textContent!, location.href)
      .searchParams.get('q')).toBe('tag:"person/Anna \\"A\\""'))
  })

  /** A name with a double quote is searched for in single quotes. */
  it('moves to the new list from a name with a double quote', async () => {
    seed()
    const query = "tag:'person/Petr \"Starý\"'"
    window.__homeGallery!.searchQuery = query
    Object.assign(window.__homeGallery!.searchPage!, {nameable: true, title: 'Petr "Starý"', name: 'Petr "Starý"'})
    worker.use(http.get('*/api/search.json', ({request}) => HttpResponse.json(
      new URL(request.url).searchParams.get('q') === query ? window.__homeGallery!.searchPage : searchPage([]))),
      http.post('*/api/events', () => new HttpResponse(null, {status: 201})))
    vi.spyOn(window, 'prompt').mockReturnValue('Petr')
    renderGallery(`/photos?${new URLSearchParams({q: query})}`)
    await userEvent.click(await screen.findByTitle('Rename'))
    await waitFor(() => expect(new URL(screen.getByLabelText('Current URL').textContent!, location.href)
      .searchParams.get('q')).toBe('tag:"person/Petr"'))
  })

  /** The old name's list is empty as soon as the change is in, before the answer and the new list are there. */
  it.each([['tag:"person/Ana"', false], ["tag:'person/Petr \"Starý\"'", false], ['tag:"person/Ana"', true]])(
    'keeps the photos of %s while it is renamed, and leaves alone who went elsewhere: %s', async (query, leaves) => {
      seed()
      window.__homeGallery!.searchQuery = query
      const old = {...searchPage([item({id: 'one', tags: []})]), title: 'Ana', name: 'Ana', nameable: true}
      Object.assign(window.__homeGallery!.searchPage!, old)
      let stream: ReadableStreamDefaultController<Uint8Array>
      let renamed = false
      let answer = () => {}
      worker.use(http.get('*/api/events/stream', () => new HttpResponse(new ReadableStream({
        start: controller => { stream = controller },
      }), {headers: {'Content-Type': 'text/event-stream'}})),
      http.get('*/api/search.json', async ({request}) => {
        const asked = new URL(request.url).searchParams.get('q')!
        if (asked === 'tag:"person/Petr"') {
          if (!renamed) return HttpResponse.json(searchPage([]))
          await delay(300)
          return HttpResponse.json({...old, title: 'Petr', name: 'Petr'})
        }
        return HttpResponse.json(renamed ? searchPage([]) : old)
      }), http.post('*/api/events', async () => {
        renamed = true
        stream.enqueue(new TextEncoder().encode('data: {"type":"userAction"}\n\n'))
        await new Promise<void>(resolve => { answer = resolve })
        return new HttpResponse(null, {status: 201})
      }))
      vi.spyOn(window, 'prompt').mockReturnValue('Petr')
      const {router} = renderGallery(`/photos?${new URLSearchParams({q: query})}`)
      const at = () => new URL(screen.getByLabelText('Current URL').textContent!, location.href)
      await waitFor(() => expect(stream).toBeTruthy())
      await userEvent.click(await screen.findByTitle('Rename'))
      await waitFor(() => expect(renamed).toBe(true))
      await delay(200)
      expect(tile('one')).not.toBeNull()
      expect(screen.queryByText('This person was sorted anew.')).toBeNull()
      if (leaves) await act(() => router.navigate('/photos?q=year%3A2024'))
      answer()
      if (leaves) {
        await delay(200)
        expect(at().searchParams.get('q')).toBe('year:2024')
        return
      }
      await waitFor(() => expect(at().searchParams.get('q')).toBe('tag:"person/Petr"'))
      expect(tile('one')).not.toBeNull()
      await screen.findByRole('button', {name: 'Petr'})
    })

  /** One name is one card, so a name that somebody carries is asked about before it joins two people. */
  it.each([['tag:"person/Ana"', 'Ana'], ['face:abc.0', '']])(
    'asks before the person of %s gets a name that somebody has', async (query, name) => {
      seed()
      window.__homeGallery!.searchQuery = query
      Object.assign(window.__homeGallery!.searchPage!, {nameable: true, title: name || 'Unnamed person', name: name || undefined})
      const post = vi.fn(() => new HttpResponse(null, {status: 201}))
      worker.use(http.get('*/api/search.json', () => HttpResponse.json(window.__homeGallery!.searchPage)),
        http.post('*/api/events', post))
      vi.spyOn(window, 'prompt').mockReturnValue('Petr')
      const confirm = vi.spyOn(window, 'confirm').mockReturnValueOnce(false).mockReturnValueOnce(true)
      renderGallery(`/photos?${new URLSearchParams({q: query})}`)
      const title = () => screen.getByRole<HTMLButtonElement>('button', {name: name || 'Name this person'})
      await userEvent.click(title())
      await waitFor(() => expect(title().disabled).toBe(false))
      expect(confirm).toHaveBeenCalledWith('There is already a Petr. Put both on one card? This cannot be undone.')
      expect(post).not.toHaveBeenCalled()
      await userEvent.click(title())
      await waitFor(() => expect(post).toHaveBeenCalledOnce())
    })

  it('does not ask when only the letters of a name change their case', async () => {
    seed()
    window.__homeGallery!.searchQuery = 'tag:"person/petr"'
    Object.assign(window.__homeGallery!.searchPage!, {nameable: true, title: 'petr', name: 'petr'})
    const post = vi.fn(() => new HttpResponse(null, {status: 201}))
    worker.use(http.get('*/api/search.json', () => HttpResponse.json(window.__homeGallery!.searchPage)),
      http.post('*/api/events', post))
    vi.spyOn(window, 'prompt').mockReturnValue('Petr')
    const confirm = vi.spyOn(window, 'confirm')
    renderGallery(`/photos?${new URLSearchParams({q: 'tag:"person/petr"'})}`)
    await userEvent.click(screen.getByRole('button', {name: 'petr'}))
    await waitFor(() => expect(post).toHaveBeenCalledOnce())
    expect(confirm).not.toHaveBeenCalled()
  })

  it('says why a name was not saved', async () => {
    seed()
    window.__homeGallery!.searchQuery = 'face:abc.0'
    window.__homeGallery!.searchPage!.nameable = true
    vi.spyOn(window, 'prompt').mockReturnValue('Anna')
    worker.use(http.get('*/api/search.json', ({request}) => HttpResponse.json(
      new URL(request.url).searchParams.get('q') === 'face:abc.0' ? window.__homeGallery!.searchPage : searchPage([]))),
      http.post('*/api/events', () => HttpResponse.error()))
    renderGallery('/photos?q=face%3Aabc.0')
    await userEvent.click(await screen.findByRole('button', {name: 'Name this person'}))
    expect((await screen.findByRole('alert')).textContent).toBe('The name was not saved. No connection. Try again.')
    expect(screen.getByRole('button', {name: 'Name this person'})).toBeTruthy()
  })

  /** Empty or cancelled names leave the event log unchanged. */
  it.each(['', '   ', null])('does not name a person with prompt result %s', async name => {
    seed()
    window.__homeGallery!.searchQuery = 'face:abc.0'
    window.__homeGallery!.searchPage!.nameable = true
    vi.spyOn(window, 'prompt').mockReturnValue(name)
    const post = vi.fn(() => new HttpResponse(null, {status: 201}))
    worker.use(http.post('*/api/events', post))
    renderGallery('/photos?q=face%3Aabc.0')
    await menuAction('Name this person')
    expect(post).not.toHaveBeenCalled()
  })

  /** Ordinary lists and share sessions offer no naming action. */
  it.each([['tag:summer', false, false], ['face:abc.0', true, true]])(
    'omits Name this person for %s with share session: %s', async (query, nameable, shareSession) => {
      seed()
      window.__homeGallery!.searchQuery = query
      window.__homeGallery!.searchPage!.nameable = nameable
      if (shareSession) window.__homeGallery!.shareSession = true
      renderGallery(`/photos?q=${encodeURIComponent(query)}`)
      await userEvent.click(screen.getByRole('button', {name: 'Actions'}))
      expect(screen.queryByRole('button', {name: 'Name this person'})).toBeNull()
    })

  it.each([true, false])('offers Name this person exactly when the page is nameable: %s', async nameable => {
    seed()
    window.__homeGallery!.searchQuery = 'face:abc.0'
    window.__homeGallery!.searchPage!.nameable = nameable
    renderGallery('/photos?q=face%3Aabc.0')
    await userEvent.click(screen.getByRole('button', {name: 'Actions'}))
    expect(screen.queryByRole('button', {name: 'Name this person'}) != null).toBe(nameable)
  })

  it.each(['100%', 'a/b', 'a%2Fb', '#hash?', 'tag:"summer trip"'])('RV101/RV117: sends literal query %s once decoded', async term => {
    const queries: string[] = []
    worker.use(http.get('*/api/search.json', ({request}) => {
      queries.push(new URL(request.url).searchParams.get('q')!)
      return HttpResponse.json(searchPage([]))
    }))
    renderGallery(`/search/${encodeURIComponent(term)}`)
    await waitFor(() => expect(queries).toEqual([term]))
    expect(screen.getByRole('textbox', {name: 'Search photos, tags, places'}).getAttribute('value')).toBe(term)
  })

  it.each(['/years/2024', '/similar/seed', '/faces/seed/1', '/map?q=tag%3Aold'])('searches the whole gallery from %s', async path => {
    const queries: string[] = []
    worker.use(http.get('*/api/search.json', ({request}) => {
      queries.push(new URL(request.url).searchParams.get('q')!)
      return HttpResponse.json(searchPage([]))
    }))
    renderGallery(path)
    expect(screen.queryByRole('textbox')).toBeNull()
    await userEvent.click(screen.getByRole('button', {name: 'Home'}))
    await userEvent.click(await screen.findByRole('button', {name: 'Search'}))
    const field = screen.getByRole('textbox', {name: 'Search photos, tags, places'})
    await userEvent.fill(field, 'red boat order by date asc')
    await userEvent.keyboard('{Enter}')
    await waitFor(() => expect(queries.at(-1)).toBe('red boat order by date asc'))
  })

  it('RV127: a search from Tags opens its results without a prior list location', async () => {
    seed()
    renderGallery('/')
    await userEvent.click(screen.getByRole('button', {name: 'Search'}))
    await userEvent.fill(screen.getByRole('textbox', {name: 'Search photos, tags, places'}), 'tag:beach')
    await userEvent.keyboard('{Enter}')
    await waitFor(() => expect(screen.getByLabelText('Current URL').textContent).toBe('/search/tag%3Abeach'))
  })

  /** Enter on the short name of exactly one personal tag searches that tag. */
  it('searches the one personal tag a short name stands for', async () => {
    seed()
    const tag = (name: string) => ({name, query: `tag:"${name}"`, count: 1})
    let tags = [tag('@alice/dog'), tag('summer')]
    worker.use(http.get('*/api/suggest.json', () => HttpResponse.json({...suggested, tags})))
    renderGallery('/')
    await userEvent.click(screen.getByRole('button', {name: 'Search'}))
    const field = screen.getByRole('textbox', {name: 'Search photos, tags, places'})
    await userEvent.fill(field, 'dog')
    await userEvent.keyboard('{Enter}')
    await waitFor(() => expect(screen.getByLabelText('Current URL').textContent)
      .toBe('/search/tag%3A%22%40alice%2Fdog%22'))
    tags = [tag('@alice/Sunday walk'), tag('summer')]
    await userEvent.click(screen.getByRole('button', {name: 'Search'}))
    await userEvent.fill(screen.getByRole('textbox', {name: 'Search photos, tags, places'}), 'Sunday walk')
    await userEvent.keyboard('{Enter}')
    await waitFor(() => expect(screen.getByLabelText('Current URL').textContent)
      .toBe('/search/tag%3A%22%40alice%2FSunday%20walk%22'))
    tags = [tag('@alice/dog'), tag('@bob/dog')]
    await userEvent.click(screen.getByRole('button', {name: 'Search'}))
    await userEvent.fill(screen.getByRole('textbox', {name: 'Search photos, tags, places'}), 'dog')
    await userEvent.keyboard('{Enter}')
    await waitFor(() => expect(screen.getByLabelText('Current URL').textContent).toBe('/search/dog'))
  })

  /** A tag lookup that returns after the search was cleared does not search. */
  it('drops a late personal-tag lookup after Clear search', async () => {
    seed()
    worker.use(http.get('*/api/suggest.json', async () => {
      await delay(400)
      return HttpResponse.json({...suggested, tags: [{name: '@alice/dog', query: 'tag:"@alice/dog"', count: 1}]})
    }))
    renderGallery('/')
    await userEvent.click(screen.getByRole('button', {name: 'Search'}))
    await userEvent.fill(screen.getByRole('textbox', {name: 'Search photos, tags, places'}), 'dog')
    await userEvent.keyboard('{Enter}')
    await userEvent.click(screen.getByRole('button', {name: 'Clear search'}))
    await delay(800)
    expect(screen.getByLabelText('Current URL').textContent).toBe('/')
  })

  it('RV102/RV165: ignores stored query and selection on a fresh home visit', async () => {
    localStorage.setItem('gallery-search', JSON.stringify({state: {search: 'unrelated'}}))
    localStorage.setItem('gallery-edit-mode', JSON.stringify({state: {selectedIds: {stale: true}}}))
    seed()
    renderGallery('/photos?q=')
    expect(screen.getAllByRole('button', {name: /^Open /})).toHaveLength(2)
    expect(screen.queryByRole('textbox')).toBeNull()
    expect(screen.queryByText(/selected$/)).toBeNull()
    await menuAction('Select photos')
    expect(await screen.findByText('0 selected')).toBeTruthy()
  })

  it('uses suggestion query strings verbatim and keeps tiles in viewing mode', async () => {
    seed()
    const query = 'tag:"summer trip" order by date asc'
    worker.use(http.get('*/api/suggest.json', () => HttpResponse.json({...suggested,
      tags: [{name: 'Summer trip', query, count: 2}]})))
    renderGallery('/')
    await userEvent.click(screen.getByRole('button', {name: 'Search'}))
    await userEvent.click(await screen.findByRole('button', {name: 'Summer trip'}))
    await waitFor(() => expect(screen.getByLabelText('Current URL').textContent)
      .toBe(`/search/${encodeURIComponent(query)}`))
    expect(screen.queryByRole('complementary')).toBeNull()
    await userEvent.click(await screen.findByRole('button', {name: /^Open /}))
    await waitFor(() => expect(screen.getByLabelText('Current URL').textContent).toContain('/view/'))
  })

  it('RV124/RV125/RV126: trims pasted tags and uses explicit removal on matching selected photos', async () => {
    seed()
    const events: TagEvent[] = []
    worker.use(http.post('*/api/events', async ({request}) => {
      events.push(await request.json() as TagEvent)
      return new HttpResponse(null, {status: 204})
    }))
    renderGallery('/photos?q=')
    await menuAction('Select photos')
    await userEvent.click(screen.getByRole('button', {name: 'Select all loaded'}))
    await userEvent.click(screen.getByRole('button', {name: 'Edit tags'}))
    await userEvent.fill(screen.getByRole('combobox', {name: 'Add tag'}), ' beach , alps , coast')
    await waitFor(() => expect(events).toHaveLength(3))
    expect(events.map(event => event.actions[0])).toEqual([
      {action: 'addTag', value: 'beach'}, {action: 'addTag', value: 'alps'}, {action: 'addTag', value: 'coast'},
    ])
    expect(events[0].targetIds).toEqual(['one', 'two'])
    await userEvent.click(screen.getByRole('button', {name: 'Remove tag summer'}))
    await waitFor(() => expect(events).toHaveLength(4))
    expect(events[3].targetIds).toEqual(['one'])
    expect(events[3].actions).toEqual([{action: 'removeTag', value: 'summer'}])
    expect(await screen.findByText('summer removed from 1 photo.')).toBeTruthy()
    expect(screen.getByRole('button', {name: 'Remove tag summer'})).toBeTruthy()
  })

  /** A tag reads the same everywhere; a user's own tag names the user. */
  it('shows a tag by its name, and stores what is typed or chosen', async () => {
    seed()
    const tag = (name: string) => ({name, query: `tag:"${name}"`, count: 1})
    const tags = ['journey/trip/Paris January 2023', '@babi/Zahrada', 'person/Anna', 'sea', '@babi/sea']
    const events: TagEvent[] = []
    worker.use(
      http.get('*/api/suggest.json', () => HttpResponse.json({...suggested, tags: tags.map(tag), recent: []})),
      http.post('*/api/events', async ({request}) => {
        events.push(await request.json() as TagEvent)
        return new HttpResponse(null, {status: 204})
      }),
    )
    renderGallery('/')
    await userEvent.click(screen.getByRole('button', {name: 'Search'}))
    for (const name of ['Paris January 2023', 'Zahrada · babi', 'Anna', 'sea', 'sea · babi'])
      expect(await screen.findByRole('button', {name})).toBeTruthy()
    await userEvent.click(screen.getByRole('button', {name: 'Zahrada · babi'}))
    await waitFor(() => expect(screen.getByLabelText('Current URL').textContent)
      .toBe(`/search/${encodeURIComponent('tag:"@babi/Zahrada"')}`))
    await userEvent.click(await screen.findByRole('button', {name: 'Select photos'}))
    await userEvent.click(screen.getByRole('button', {name: 'Select all loaded'}))
    await userEvent.click(screen.getByRole('button', {name: 'Edit tags'}))
    await userEvent.fill(await screen.findByRole('combobox', {name: 'Add tag'}), 'Paris January 2023')
    await userEvent.keyboard('{Enter}')
    await waitFor(() => expect(events.map(event => event.actions[0].value)).toEqual(['journey/trip/Paris January 2023']))
    expect(await screen.findByText('Paris January 2023 added to 1 photo.')).toBeTruthy()
    const options = [...document.querySelectorAll<HTMLOptionElement>('#tag-suggestions option')]
    expect(options.map(option => option.value)).toEqual(tags)
    expect(options.map(option => option.label))
      .toEqual(['Paris January 2023', 'Zahrada · babi', 'Anna', 'sea', 'sea · babi'])
    for (const text of ['Zahrada', 'Anna', 'person/Anna', '@babi/Zahrada']) {
      await userEvent.fill(screen.getByRole('combobox', {name: 'Add tag'}), text)
      await userEvent.keyboard('{Enter}')
    }
    await waitFor(() => expect(events.slice(1).map(event => event.actions[0].value))
      .toEqual(['Zahrada', 'person/Anna', 'person/Anna', '@babi/Zahrada']))
  })

  it('waits for the first tag list, and keeps it while the next one loads', async () => {
    seed()
    let answer = () => {}
    const first = new Promise<void>(resolve => { answer = resolve })
    let reload = () => {}
    vi.stubGlobal('EventSource', class {
      onmessage: ((message: {data: string}) => void) | null = null
      constructor() { reload = () => this.onmessage?.({data: JSON.stringify({type: 'server', action: 'databaseReloaded'})}) }
      close() {}
    })
    const trip = 'journey/trip/Alps'
    let asked = 0
    const events: TagEvent[] = []
    worker.use(
      http.get('*/api/search.json', () => HttpResponse.json(window.__homeGallery!.searchPage)),
      http.get('*/api/suggest.json', async () => {
        if (++asked > 1) await delay('infinite')
        await first
        return HttpResponse.json({...suggested, tags: [{name: trip, query: '', count: 1}]})
      }),
      http.post('*/api/events', async ({request}) => {
        events.push(await request.json() as TagEvent)
        return new HttpResponse(null, {status: 204})
      }),
    )
    renderGallery('/photos?q=')
    await menuAction('Select photos')
    await userEvent.click(screen.getByRole('button', {name: 'Select one'}))
    await userEvent.click(screen.getByRole('button', {name: 'Edit tags'}))
    const input = screen.getByRole('combobox', {name: 'Add tag'})
    const add = screen.getByRole<HTMLButtonElement>('button', {name: 'Add'})
    await userEvent.fill(input, 'Alps,')
    expect(add.disabled).toBe(true)
    await userEvent.keyboard('{Enter}')
    expect(events).toEqual([])
    answer()
    await waitFor(() => expect(add.disabled).toBe(false))
    await userEvent.click(add)
    await waitFor(() => expect(events).toHaveLength(1))
    act(() => reload())
    await waitFor(() => expect(asked).toBe(2))
    await userEvent.fill(input, 'Alps')
    await userEvent.keyboard('{Enter}')
    await waitFor(() => expect(events.map(event => event.actions[0].value)).toEqual([trip, trip]))
    vi.unstubAllGlobals()
  })

  /** Personal additions gain the user's prefix; existing tag names stay unchanged across a remount. */
  it('adds a tag only for me', async () => {
    seed()
    window.__homeGallery!.user = {username: 'alice'}
    const events: TagEvent[] = []
    worker.use(
      http.get('*/api/suggest.json', () => HttpResponse.json({...suggested,
        recent: ['@alice/beach', 'summer']})),
      http.post('*/api/events', async ({request}) => {
        events.push(await request.json() as TagEvent)
        return new HttpResponse(null, {status: 204})
      }),
    )
    const {unmount} = renderGallery('/photos?q=')
    await menuAction('Select photos')
    await userEvent.click(screen.getByRole('button', {name: 'Select one'}))
    await userEvent.click(screen.getByRole('button', {name: 'Edit tags'}))
    const checkbox = screen.getByRole('checkbox', {name: 'Add to my tags'})
    expect(screen.getByText('Other gallery users can browse these tags in Settings → Users.')).toBeTruthy()
    expect((checkbox as HTMLInputElement).checked).toBe(false)
    await userEvent.click(checkbox)
    await userEvent.fill(screen.getByRole('combobox', {name: 'Add tag'}), ' summer ')
    await userEvent.click(screen.getByRole('button', {name: 'Add'}))
    await waitFor(() => expect(events).toHaveLength(1))
    await userEvent.click(await screen.findByRole('button', {name: 'beach · alice'}))
    await waitFor(() => expect(events).toHaveLength(2))
    await userEvent.click(screen.getByRole('button', {name: 'summer'}))
    await waitFor(() => expect(events).toHaveLength(3))
    await userEvent.fill(screen.getByRole('combobox', {name: 'Add tag'}), '@alice/typed')
    await userEvent.keyboard('{Enter}')
    await waitFor(() => expect(events).toHaveLength(4))
    await userEvent.click(screen.getByRole('button', {name: 'Remove tag summer'}))
    await waitFor(() => expect(events).toHaveLength(5))
    expect(events.map(event => event.actions[0])).toEqual([
      {action: 'addTag', value: '@alice/summer'},
      {action: 'addTag', value: '@alice/beach'},
      {action: 'addTag', value: '@alice/summer'},
      {action: 'addTag', value: '@alice/typed'},
      {action: 'removeTag', value: 'summer'},
    ])
    expect(events.every(event => event.targetIds.length === 1 && event.targetIds[0] === 'one')).toBe(true)
    unmount()
    renderGallery('/photos?q=')
    await menuAction('Select photos')
    await userEvent.click(screen.getByRole('button', {name: 'Select one'}))
    await userEvent.click(screen.getByRole('button', {name: 'Edit tags'}))
    const remembered = screen.getByRole('checkbox', {name: 'Add to my tags'})
    expect((remembered as HTMLInputElement).checked).toBe(true)
    await userEvent.click(remembered)
    await userEvent.fill(screen.getByRole('combobox', {name: 'Add tag'}), 'summer')
    await userEvent.keyboard('{Enter}')
    await waitFor(() => expect(events).toHaveLength(6))
    expect(events[5].actions).toEqual([{action: 'addTag', value: 'summer'}])
  })

  /** Anonymous additions stay shared even when the browser remembers personal tags. */
  it('omits Add to my tags without a user', async () => {
    seed()
    localStorage.setItem('gallery-single-view', JSON.stringify({state: {personalTags: true}}))
    const events: TagEvent[] = []
    worker.use(http.post('*/api/events', async ({request}) => {
      events.push(await request.json() as TagEvent)
      return new HttpResponse(null, {status: 204})
    }))
    renderGallery('/photos?q=')
    await menuAction('Select photos')
    await userEvent.click(screen.getByRole('button', {name: 'Select one'}))
    await userEvent.click(screen.getByRole('button', {name: 'Edit tags'}))
    expect(screen.queryByRole('checkbox', {name: 'Add to my tags'})).toBeNull()
    await userEvent.fill(screen.getByRole('combobox', {name: 'Add tag'}), 'summer')
    await userEvent.keyboard('{Enter}')
    await waitFor(() => expect(events).toHaveLength(1))
    expect(events[0].actions).toEqual([{action: 'addTag', value: 'summer'}])
  })

  /** The editor names an untagged target and Done is its primary action. */
  it('shows an empty tag state and a primary Done', async () => {
    seed()
    renderGallery('/photos?q=')
    await menuAction('Select photos')
    await userEvent.click(screen.getByRole('button', {name: 'Select two'}))
    await userEvent.click(screen.getByRole('button', {name: 'Edit tags'}))
    expect(screen.getByText('No tags on this photo yet.')).toBeTruthy()
    expect(screen.getByRole('button', {name: 'Done'}).className).toBe('primary')
    await userEvent.click(screen.getByRole('button', {name: 'Select one'}))
    expect(await screen.findByRole('heading', {name: 'Current tags'})).toBeTruthy()
    expect(screen.queryByText(/^No tags on/)).toBeNull()
  })

  it('retries a failed tag chip with its exact event ID and targets', async () => {
    seed()
    const events: TagEvent[] = []
    worker.use(http.post('*/api/events', async ({request}) => {
      events.push(await request.json() as TagEvent)
      return events.length === 1 ? new HttpResponse('disk full', {status: 500}) : new HttpResponse(null, {status: 204})
    }))
    renderGallery('/photos?q=')
    await menuAction('Select photos')
    await userEvent.click(screen.getByRole('button', {name: 'Select one'}))
    await userEvent.click(screen.getByRole('button', {name: 'Edit tags'}))
    await userEvent.fill(screen.getByRole('combobox', {name: 'Add tag'}), 'beach')
    await userEvent.keyboard('{Enter}')
    expect((await screen.findByRole('alert')).textContent).toContain('disk full')
    await userEvent.click(screen.getByRole('button', {name: 'Select two'}))
    await userEvent.click(screen.getByRole('button', {name: 'Retry adding beach to 1 photo'}))
    await waitFor(() => expect(events).toHaveLength(2))
    expect(events[1]).toEqual(events[0])
    await waitFor(() => expect(screen.queryByRole('alert')).toBeNull())
  })

  it('keeps a delayed failed chip across panel close and retries the same event after reopening', async () => {
    seed()
    const events: TagEvent[] = []
    let finish: (() => void) | undefined
    const delayed = new Promise<void>(resolve => { finish = resolve })
    worker.use(http.post('*/api/events', async ({request}) => {
      events.push(await request.json() as TagEvent)
      if (events.length === 1) {
        await delayed
        return new HttpResponse('storage unavailable', {status: 503})
      }
      return new HttpResponse(null, {status: 204})
    }))
    renderGallery('/photos?q=')
    await menuAction('Select photos')
    await userEvent.click(screen.getByRole('button', {name: 'Select one'}))
    await userEvent.click(screen.getByRole('button', {name: 'Edit tags'}))
    await userEvent.fill(screen.getByRole('combobox', {name: 'Add tag'}), 'holiday')
    await userEvent.keyboard('{Enter}')
    await waitFor(() => expect(events).toHaveLength(1))
    await userEvent.click(screen.getByRole('button', {name: 'Done'}))
    finish!()
    await menuAction('Tag changes (1)')
    await userEvent.click(await screen.findByRole('button', {name: /^Retry adding holiday to/}))
    await waitFor(() => expect(events).toHaveLength(2))
    expect(events[1]).toEqual(events[0])
    expect(events[1].targetIds).toEqual(['one'])
    await waitFor(() => expect(screen.queryByRole('alert')).toBeNull())
  })

  it('reaches a failed tag change from Home Settings', async () => {
    seed()
    const events: TagEvent[] = []
    worker.use(http.post('*/api/events', async ({request}) => {
      events.push(await request.json() as TagEvent)
      return events.length === 1 ? new HttpResponse('storage unavailable', {status: 503}) : new HttpResponse(null, {status: 204})
    }))
    renderGallery('/photos?q=')
    await menuAction('Select photos')
    await userEvent.click(screen.getByRole('button', {name: 'Select one'}))
    await userEvent.click(screen.getByRole('button', {name: 'Edit tags'}))
    await userEvent.fill(screen.getByRole('combobox', {name: 'Add tag'}), 'holiday')
    await userEvent.keyboard('{Enter}')
    await screen.findByRole('alert')
    await userEvent.click(screen.getByRole('button', {name: 'Done'}))
    await userEvent.click(screen.getByRole('button', {name: 'Home'}))
    await userEvent.click(await screen.findByRole('button', {name: 'Settings'}))
    await userEvent.click(await screen.findByRole('button', {name: 'Tag changes (1)'}))
    await userEvent.click(await screen.findByRole('button', {name: /^Retry adding holiday to/}))
    await waitFor(() => expect(events).toHaveLength(2))
    expect(events[1]).toEqual(events[0])
  })

  it('creates tag event IDs when crypto.randomUUID is unavailable on an HTTP origin', async () => {
    seed()
    const getRandomValues = crypto.getRandomValues.bind(crypto)
    vi.stubGlobal('crypto', {getRandomValues})
    const saved: TagEvent[] = []
    worker.use(http.post('*/api/events', async ({request}) => {
      saved.push(await request.json() as TagEvent)
      return new HttpResponse(null, {status: 204})
    }))
    renderGallery('/photos?q=')
    await menuAction('Select photos')
    await userEvent.click(screen.getByRole('button', {name: 'Select one'}))
    await userEvent.click(screen.getByRole('button', {name: 'Edit tags'}))
    await userEvent.fill(screen.getByRole('combobox', {name: 'Add tag'}), 'holiday')
    await userEvent.keyboard('{Enter}')
    await userEvent.fill(screen.getByRole('combobox', {name: 'Add tag'}), 'summer')
    await userEvent.keyboard('{Enter}')
    await waitFor(() => expect(saved).toHaveLength(2))
    saved.forEach(event => expect(event.id).toMatch(/^[0-9a-f]{8}-[0-9a-f]{4}-4[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$/))
    expect(saved[1].id).not.toBe(saved[0].id)
  })

  it('RV164: a missing range anchor falls back to the clicked photo', async () => {
    let reload: () => void = () => {}
    class Source {
      onmessage: ((event: {data: string}) => void) | null = null
      close() {}
      constructor() { reload = () => this.onmessage?.({data: JSON.stringify({type: 'server', action: 'databaseReloaded'})}) }
    }
    vi.stubGlobal('EventSource', Source)
    window.__homeGallery = {searchQuery: '', searchPage: searchPage([item({id: 'one'}), item({id: 'two'})])}
    worker.use(http.get('*/api/search.json', () => HttpResponse.json(searchPage([item({id: 'photo-1'})]))))
    renderGallery('/photos?q=')
    await menuAction('Select photos')
    await userEvent.click(screen.getByRole('button', {name: 'Select one'}))
    act(reload)
    await screen.findByRole('button', {name: 'Select photo-1'})
    await userEvent.keyboard('{Shift>}')
    await userEvent.click(screen.getByRole('button', {name: 'Select photo-1'}))
    await userEvent.keyboard('{/Shift}')
    expect(screen.getByRole('button', {name: 'Select photo-1'}).getAttribute('aria-pressed')).toBe('true')
    await userEvent.click(screen.getByRole('button', {name: 'Done'}))
    expect(screen.queryByText(/selected$/)).toBeNull()
  })

  it('refreshes the authoritative page and closes its SSE connection on unmount', async () => {
    class Source {
      static instances: Source[] = []
      onmessage: ((event: {data: string}) => void) | null = null
      close = vi.fn()
      constructor(public url: string) { Source.instances.push(this) }
    }
    vi.stubGlobal('EventSource', Source)
    window.__homeGallery = {searchQuery: '', searchPage: searchPage([item({id: 'before'})])}
    const offsets: string[] = []
    worker.use(http.get('*/api/search.json', ({request}) => {
      offsets.push(new URL(request.url).searchParams.get('offset')!)
      return HttpResponse.json(searchPage([item({id: 'after'})]))
    }))
    const {unmount} = renderGallery('/photos?q=')
    expect(tile('before')).toBeTruthy()
    act(() => Source.instances[0].onmessage!({data: JSON.stringify({type: 'server', action: 'databaseReloaded'})}))
    expect(await findTile('after')).toBeTruthy()
    expect(offsets).toEqual(['0'])
    unmount()
    expect(Source.instances[0].close).toHaveBeenCalledOnce()
  })

  // A reconnect greets with the number of the loaded generation: an open tab must not wake the disks.
  it('asks again only when the number of the generation changed', async () => {
    let send = (_: object) => {}
    vi.stubGlobal('EventSource', class {
      onmessage: ((event: {data: string}) => void) | null = null
      close() {}
      constructor() { send = message => this.onmessage!({data: JSON.stringify(message)}) }
    })
    window.__homeGallery = {generation: 7, searchQuery: '', searchPage: searchPage([item({id: 'before'})])}
    let requests = 0
    worker.use(http.get('*/api/search.json', () => {
      requests++
      return HttpResponse.json(searchPage([item({id: 'after'})]))
    }))
    renderGallery('/photos?q=')
    const reloaded = (generation: number) => act(() => send({type: 'server', action: 'databaseReloaded', generation}))
    reloaded(7)
    expect(requests).toBe(0)
    reloaded(8)
    await waitFor(() => expect(requests).toBe(1))
    act(() => send({type: 'server', action: 'generation', generation: 9}))
    reloaded(9)
    await new Promise(resolve => setTimeout(resolve, 100))
    expect(requests).toBe(1)
  })

  it('shows only browsing cards in a share session', async () => {
    seed()
    window.__homeGallery!.shareSession = true
    renderGallery('/photos?q=')
    expect(await findTile('one')).toBeTruthy()
    expect(screen.queryByRole('button', {name: 'Select one'})).toBeNull()
  })

  /** A list with downloadable originals sends its query and the password it shows, including share sessions. */
  it.each([false, true])('offers Download as ZIP with share session: %s', async shareSession => {
    window.__homeGallery = {shareSession,
      sources: [{indexName: 'Camera roll', downloadable: true}],
      searchQuery: 'tag:summer', searchPage: searchPage()}
    renderGallery('/photos?q=tag%3Asummer')
    await userEvent.click(screen.getByRole('button', {name: 'Actions'}))
    await userEvent.click(screen.getByRole('button', {name: 'Download as ZIP'}))
    const first = zipForm()
    expect([first.method, first.action, first.fields]).toEqual(['post', 'api/zip', {q: 'tag:summer', password: first.password}])
    expect(first.password).toMatch(/^([bdfghjkmnprstv][aeiou]){3}[-+!?][2-9]{2}$/)
    await userEvent.click(screen.getByRole('button', {name: 'Close Download'}))
    await menuAction('Download as ZIP')
    expect(zipForm().password).not.toBe(first.password)
  })

  /** Empty lists and sources without downloadable originals offer no album download. */
  it.each(['no sources', 'not downloadable', 'no results'])(
    'omits Download as ZIP with %s', async condition => {
      const results = searchPage(condition === 'no results' ? [] : [item()])
      window.__homeGallery = {searchQuery: 'tag:summer',
        sources: condition === 'no sources' ? [] : [{indexName: 'Camera roll',
          downloadable: condition !== 'not downloadable'}], searchPage: results}
      worker.use(http.get('*/api/search.json', () => HttpResponse.json(results)))
      renderGallery('/photos?q=tag%3Asummer')
      await userEvent.click(screen.getByRole('button', {name: 'Actions'}))
      expect(screen.queryByRole('button', {name: 'Download as ZIP'})).toBeNull()
    })

  it('offers search results and selected photos as a ZIP', async () => {
    seed()
    window.__homeGallery!.sources = [{indexName: 'Camera roll', downloadable: true}]
    renderGallery('/search/tag%3Asummer')
    await userEvent.click(await screen.findByRole('button', {name: 'Actions'}))
    await userEvent.click(screen.getByRole('button', {name: 'Download as ZIP'}))
    expect(zipForm().fields.q).toBe('tag:summer')
    await menuAction('Select photos')
    expect(screen.queryByRole('button', {name: 'Download'})).toBeNull()
    await userEvent.click(await findTile('photo-1'))
    await userEvent.click(screen.getByRole('button', {name: 'Download'}))
    const {fields, password} = zipForm()
    expect(fields).toEqual({id: 'photo-1', password})
    await userEvent.click(screen.getByRole('button', {name: 'Close Download'}))
    expect(document.querySelector('.selection-actions [role="status"]')?.textContent).toBe('1 selected')
  })

  /** Home, map, category and single-photo routes offer no album download. */
  it.each(['/', '/map?q=tag%3Asummer',
    '/browse/albums', '/view/one'])(
    'omits Download as ZIP on %s', async path => {
      seed()
      window.__homeGallery!.sources = [{indexName: 'Camera roll', downloadable: true}]
      renderGallery(path)
      const menu = screen.queryByRole('button', {name: 'Actions'}) ||
        screen.queryByRole('button', {name: 'Settings'})
      if (menu) await userEvent.click(menu)
      expect(screen.queryByRole('button', {name: 'Download as ZIP'})).toBeNull()
    })

  it('has one tab stop per tile', async () => {
    seed()
    renderGallery('/photos?q=')
    const one = await findTile('one')
    one.focus()
    await userEvent.keyboard('{Tab}')
    expect(document.activeElement).toBe(await findTile('two'))
  })

  it('selects a tile from the keyboard after Select photos', async () => {
    seed()
    renderGallery('/photos?q=')
    await menuAction('Select photos')
    const one = await findTile('one')
    one.focus()
    await userEvent.keyboard('{Enter}')
    expect(screen.getByRole('button', {name: 'Select one'}).getAttribute('aria-pressed')).toBe('true')
  })

  it.each([['/', ''], ['/search/beach', 'beach'], ['/photos?q=tag%3Asummer', 'tag:summer'],
    ['/photos?q=year%3A2024', 'year:2024']])('plays the list on %s', async (path, query) => {
    seed()
    renderGallery(path)
    await userEvent.click(await screen.findByRole('button', {name: 'Play slideshow'}))
    expect(await screen.findByRole('main', {name: 'Slideshow'})).toBeTruthy()
    expect(screen.getByLabelText('Current URL').textContent).toBe(`/play?${new URLSearchParams({q: query})}`)
  })

  it('starts a new query at its first page, not at the photo shown before', async () => {
    const arounds: Record<string, string | null> = {}
    worker.use(http.get('*/api/search.json', ({request}) => {
      const params = new URL(request.url).searchParams
      arounds[params.get('q') || ''] = params.get('around')
      return HttpResponse.json(searchPage([item({id: 'one'}), item({id: 'two'})]))
    }))
    window.__homeGallery = {searchQuery: 'tag:old',
      searchPage: searchPage([item({id: 'one'}), item({id: 'two'})])}
    renderGallery('/photos?q=tag%3Aold')
    await findTile('two')
    await userEvent.click(screen.getByRole('button', {name: 'Home'}))
    await userEvent.click(await screen.findByRole('button', {name: 'Search'}))
    await userEvent.fill(screen.getByRole('textbox', {name: 'Search photos, tags, places'}), 'tag:new')
    await userEvent.keyboard('{Enter}')
    await waitFor(() => expect('tag:new' in arounds).toBe(true))
    expect(arounds['tag:new']).toBeNull()
  })

  it('plays from the viewed photo, titled by its query', async () => {
    window.__homeGallery = {searchQuery: 'tag:summer',
      searchPage: {...searchPage([item({id: 'one'}), item({id: 'two'})]), title: 'Tag summer'}}
    worker.use(http.get('*/api/search.json', () =>
      HttpResponse.json({...searchPage([item({id: 'one'}), item({id: 'two'})]), title: 'Tag summer', slideshow: true})))
    renderGallery('/view/two?q=tag%3Asummer')
    await userEvent.click(await screen.findByRole('button', {name: 'Play slideshow'}))
    expect(await screen.findByRole('main', {name: 'Slideshow'})).toBeTruthy()
    expect(screen.getByLabelText('Current URL').textContent).toBe('/play?q=tag%3Asummer')
    await waitFor(() => expect(screen.getByRole('main', {name: 'Slideshow'}).querySelector('img')?.alt).toMatch(/ two$/))
    expect(document.querySelector('.page-title')?.textContent).toBe('Tag summer')
  })

  it('has no Play slideshow in the viewer of a one-photo list', async () => {
    window.__homeGallery = {searchQuery: '', searchPage: searchPage([item({id: 'one'})])}
    renderGallery('/view/one')
    await screen.findByRole('img', {name: 'Trips/Summer image.jpg'})
    expect(screen.queryByRole('button', {name: 'Play slideshow'})).toBeNull()
  })

  it.each([[1440, 900], [390, 844]])('lays photo rows inside the stream scroller at %ix%i', async (width, height) => {
    await page.viewport(width, height)
    window.__homeGallery = {searchQuery: '',
      searchPage: {...searchPage(Array.from({length: 30}, (_, index) => item({id: `photo-${index}`}))), notice: 'Text matches only'}}
    renderGallery('/photos?q=')
    const stream = await screen.findByLabelText('Photo stream')
    await screen.findAllByRole('button', {name: /^Open /})
    const style = getComputedStyle(stream)
    const right = stream.getBoundingClientRect().left + stream.clientWidth - parseFloat(style.paddingRight)
    expect(stream.getBoundingClientRect().width).toBe(width)
    const notice = screen.getByText('Text matches only')
    expect(stream.getBoundingClientRect().top).toBe(notice.getBoundingClientRect().bottom)
    expect(stream.getBoundingClientRect().bottom).toBe(screen.getByRole('main').getBoundingClientRect().bottom)
    // A mouse has the quick slider in a gutter at the right; a phone's photos reach both edges.
    expect([style.paddingLeft, style.paddingRight]).toEqual(['0px', width < 768 ? '0px' : '44px'])
    const first = document.querySelectorAll('.tile')
    expect(first[0].getBoundingClientRect().left).toBe(0)
    expect(first[1].getBoundingClientRect().left - first[0].getBoundingClientRect().right).toBe(2)
    for (const tile of document.querySelectorAll('.tile'))
      expect(tile.getBoundingClientRect().right).toBeLessThanOrEqual(right + 1)
    expect(stream.scrollWidth).toBeLessThanOrEqual(stream.clientWidth)
    expect(document.documentElement.scrollWidth).toBeLessThanOrEqual(width)
    await page.viewport(1000, 700)
  })
})

describe('empty list actions', () => {
  it('offers no Select photos on an empty list', async () => {
    window.__homeGallery = {searchQuery: 'tag:unknown', searchPage: searchPage([])}
    worker.use(http.get('*/api/search.json', () => HttpResponse.json(searchPage([]))))
    renderGallery('/photos?q=tag%3Aunknown')
    await screen.findByText('No photos match tag:unknown.')
    await userEvent.click(screen.getByRole('button', {name: 'Actions'}))
    expect(screen.queryByRole('button', {name: 'Select photos'})).toBeNull()
    expect(screen.getAllByRole('button', {name: 'Clear search'}).length).toBeGreaterThan(0)
  })
})

describe('long tags', () => {
  it('wraps a long failed tag inside the phone tag panel', async () => {
    await page.viewport(390, 844)
    seed()
    worker.use(http.post('*/api/events', () => new HttpResponse('disk full', {status: 500})))
    renderGallery('/photos?q=')
    await menuAction('Select photos')
    await userEvent.click(screen.getByRole('button', {name: 'Select one'}))
    await userEvent.click(screen.getByRole('button', {name: 'Edit tags'}))
    const tag = 'Grandparentsandgrandchildrentogether'.repeat(3)
    await userEvent.fill(screen.getByRole('combobox', {name: 'Add tag'}), tag)
    await userEvent.keyboard('{Enter}')
    await screen.findByRole('button', {name: new RegExp(`^Retry adding ${tag}`)})
    const panel = screen.getByRole('complementary', {name: 'Edit tags panel'})
    expect(panel.scrollWidth).toBeLessThanOrEqual(panel.clientWidth)
    await page.viewport(1000, 700)
  })
})

/** A reload builds the app anew; only the tab's storage and history entry are left. */
it('keeps the place in a list over a reload', async () => {
  window.__homeGallery = {searchQuery: '', searchPage:
    searchPage(Array.from({length: 200}, (_, index) => item({id: `photo-${index}`})))}
  worker.use(http.get('*/api/search.json', () => HttpResponse.json(window.__homeGallery!.searchPage)))
  const view = renderGallery('/photos')
  await findTile('photo-0')
  const stream = () => document.querySelector<HTMLElement>('.stream-scroll')!
  stream().scrollTop = 1200
  await waitFor(() => expect(tile('photo-0')).toBeNull())
  const top = stream().scrollTop
  act(() => { window.dispatchEvent(new Event('pagehide')) })
  view.unmount()
  render(<AppContextProvider><AppRoutes /></AppContextProvider>)
  await waitFor(() => expect(Math.abs(stream().scrollTop - top)).toBeLessThanOrEqual(1))
})
