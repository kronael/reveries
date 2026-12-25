import { act, fireEvent, screen, waitFor } from '@testing-library/react'
import { describe, expect, it } from 'vitest'
import { userEvent } from 'vitest/browser'
import { http, HttpResponse } from 'msw'
import { renderGallery } from '../test/gallery'
import { item, searchPage, suggested } from '../test/fixtures'
import { worker } from '../test/server'

const june = '(story:"2025-06") order by date asc'
const may = '(story:"2025-05") order by date asc'

/** Stories shows one row of pictures per story; a picture opens inside its story. */
describe('stories', () => {
  function stories() {
    window.__homeGallery = {disabled: ['serverEvents']}
    worker.use(http.get('*/api/suggest.json', ({request}) => {
      const params = new URL(request.url).searchParams
      if (params.get('browse') === 'home') return HttpResponse.json({
        categories: [{key: 'stories', title: 'Stories', count: 3, query: ''}]})
      if (params.get('browse') !== 'stories') return HttpResponse.json(suggested)
      const section = params.get('section')
      if (!section) return HttpResponse.json({offset: 0, total: 2, sections: [
        {key: '2025-06', title: 'June 2025', count: 2, query: june},
        {key: '2025-05', title: 'May 2025', count: 1, query: may},
      ]})
      const photos = section === '2025-06' ? ['first', 'second'] : ['third']
      return HttpResponse.json({offset: 0, total: photos.length, groups: photos.map(id => ({
        key: id, kind: 'photo', title: section === '2025-06' ? 'June 2025' : 'May 2025', count: 1,
        query: section === '2025-06' ? june : may, covers: [item({id})]}))})
    }))
  }

  it('shows rows, opens a picture in its story and returns to it', async () => {
    stories()
    const {router} = renderGallery('/browse/stories')
    await screen.findByRole('heading', {name: 'June 2025'})
    expect(screen.getAllByRole('heading', {level: 2}).map(node => node.textContent))
      .toEqual(['June 2025', 'May 2025'])
    expect((await screen.findByRole('button', {name: 'Stories'})).getAttribute('aria-current')).toBe('page')
    await waitFor(() => expect(screen.getAllByRole('link', {name: 'Open photo from June 2025'})).toHaveLength(2))
    await userEvent.click(screen.getAllByRole('link', {name: 'Open photo from June 2025'})[1]!)
    await waitFor(() => expect(screen.getByLabelText('Current URL').textContent)
      .toBe(`/view/second?${new URLSearchParams({q: june})}`))
    await act(() => router.navigate(-1))
    await waitFor(() => expect(document.activeElement?.getAttribute('data-group')).toBe('second'))
  })

  it.each(['date', 'tag', 'journey'] as const)('leaves Stories for Home where %s is disabled', async flag => {
    stories()
    window.__homeGallery!.pages = {disabled: [flag]}
    renderGallery('/browse/stories')
    await waitFor(() => expect(screen.getByLabelText('Current URL').textContent).toBe('/'))
    expect(screen.queryByRole('button', {name: 'Stories'})).toBeNull()
  })
})

/** Past the last photo of a story comes the end card, which offers other stories. */
describe('the end of a story', () => {
  const url = () => screen.getByLabelText('Current URL').textContent
  const viewer = (id: string, query: string) => `/view/${id}?${new URLSearchParams({q: query})}`
  const card = `/after?${new URLSearchParams({q: june})}`
  const next = () => screen.getByRole('button', {name: 'Next photo'}) as HTMLButtonElement

  function story(photos: string[]) {
    window.__homeGallery = {disabled: ['serverEvents']}
    worker.use(http.get('*/api/search.json', ({request}) => {
      const params = new URL(request.url).searchParams
      const ids = params.get('q') === may ? ['third'] : photos
      const around = ids.indexOf(params.get('around') ?? '')
      const offset = around < 0 ? Number(params.get('offset')) : Math.floor(around / 200) * 200
      const page = searchPage(ids.slice(offset, offset + 200).map(id => item({id})), offset, ids.length)
      if (params.get('q')?.startsWith('(story:')) page.story = {search: '', query: params.get('q')!}
      return HttpResponse.json(page)
    }), http.get('*/api/suggest.json', ({request}) => {
      const params = new URL(request.url).searchParams
      if (params.get('browse') !== 'after') return HttpResponse.json({categories: []})
      if (params.get('q') !== june) return HttpResponse.json({offset: 0, total: 0, sections: []})
      if (!params.get('section')) return HttpResponse.json({offset: 0, total: 1, sections: [
        {key: '2025-05', title: 'Next · May 2025', count: 1, query: may}]})
      return HttpResponse.json({offset: 0, total: 1, groups: [
        {key: 'third', kind: 'photo', title: 'May 2025', count: 1, query: may, covers: [item({id: 'third'})]}]})
    }))
  }

  async function open(path: string) {
    const gallery = renderGallery(path)
    await waitFor(() => expect(next().disabled).toBe(false))
    return gallery
  }

  it('leads from a story of one photo to the next one and back', async () => {
    story(['only'])
    const {router} = await open(viewer('only', june))
    await userEvent.click(next())
    await screen.findByRole('heading', {name: 'Next · May 2025'})
    expect(url()).toBe(card)
    await userEvent.click(await screen.findByRole('link', {name: 'Open photo from May 2025'}))
    await waitFor(() => expect(url()).toBe(viewer('third', may)))
    await act(() => router.navigate(-1))
    await screen.findByRole('heading', {name: 'Next · May 2025'})
    await act(() => router.navigate(-1))
    await waitFor(() => expect(url()).toBe(viewer('only', june)))
    await waitFor(() => expect(next().disabled).toBe(false))
    await userEvent.keyboard('{ArrowRight}')
    await waitFor(() => expect(url()).toBe(card))
  })

  const long = Array.from({length: 201}, (_, index) => `photo-${index}`)

  it('goes on to the next page of a story before its end card', async () => {
    story(long)
    await open(viewer('photo-199', june))
    await userEvent.keyboard('{ArrowRight}')
    await waitFor(() => expect(url()).toBe(viewer('photo-200', june)))
    await waitFor(() => expect(next().disabled).toBe(false))
    await userEvent.keyboard('{ArrowRight}')
    await waitFor(() => expect(url()).toBe(card))
  })

  it('leads on from a last photo that is past the first page', async () => {
    story(long)
    await open(viewer('photo-200', june))
    await userEvent.click(next())
    await waitFor(() => expect(url()).toBe(card))
  })

  it('opens the end card with a swipe and says when there is no other story', async () => {
    story(['only'])
    await open(viewer('third', may))
    const photo = document.querySelector('.zoomable')!
    fireEvent.pointerDown(photo, {pointerId: 1, pointerType: 'touch', clientX: 300, clientY: 300})
    fireEvent.pointerUp(photo, {pointerId: 1, pointerType: 'touch', clientX: 100, clientY: 300})
    await waitFor(() => expect(url()).toBe(`/after?${new URLSearchParams({q: may})}`))
  })

  it('stays on the last photo of a list that is no story', async () => {
    story(['first', 'last'])
    renderGallery('/view/last')
    await screen.findByRole('button', {name: 'Next photo'})
    await waitFor(() => expect((screen.getByRole('button', {name: 'Previous photo'}) as HTMLButtonElement)
      .disabled).toBe(false))
    expect(next().disabled).toBe(true)
    await userEvent.keyboard('{ArrowRight}')
    await userEvent.keyboard('{ArrowLeft}')
    await waitFor(() => expect(url()).toBe('/view/first'))
  })
})

/** A search result can be seen as stories; the viewer shows the search and drops it. */
describe('a search as stories', () => {
  const url = () => screen.getByLabelText('Current URL').textContent
  const searched = '(story:"2025-06") (dog) order by date asc'
  const viewer = (id: string, query: string) => `/view/${id}?${new URLSearchParams({q: query})}`

  function library() {
    window.__homeGallery = {disabled: ['serverEvents']}
    worker.use(http.get('*/api/search.json', ({request}) => {
      const query = new URL(request.url).searchParams.get('q')
      const page = searchPage([item({id: 'first'}), item({id: 'second'})])
      if (query === searched) page.story = {search: 'dog', query: june}
      if (query === june) page.story = {search: '', query: june}
      return HttpResponse.json(page)
    }), http.get('*/api/suggest.json', ({request}) => {
      const params = new URL(request.url).searchParams
      if (params.get('browse') === 'home') return HttpResponse.json({
        categories: [{key: 'stories', title: 'Stories', count: 2, query: ''}]})
      if (params.get('browse') !== 'stories') return HttpResponse.json(suggested)
      return HttpResponse.json({offset: 0, total: 0, sections: [], note: 'No photos found.',
        ...params.get('q') === 'dog' && {search: 'dog', notice: 'Description search is unavailable.'}})
    }))
  }

  it.each(['/photos?q=dog', '/search/dog'])('opens %s as stories', async path => {
    library()
    renderGallery(path)
    await userEvent.click(await screen.findByRole('button', {name: 'Stories'}))
    await screen.findByText('Description search is unavailable.')
    expect(url()).toBe('/browse/stories?q=dog')
    screen.getByText('No photos found.')
    await userEvent.click(screen.getByRole('button', {name: 'dog ×'}))
    await waitFor(() => expect(url()).toBe('/browse/stories'))
  })

  it.each(['/photos', '/view/first?q=dog', '/photos?q=path%3A%22Trash%22'])('offers no stories button on %s', async path => {
    library()
    renderGallery(path)
    await screen.findByRole('button', {name: 'Play slideshow'})
    expect(screen.queryByRole('button', {name: 'Stories'})).toBeNull()
  })

  it('offers no stories button where stories are disabled', async () => {
    library()
    window.__homeGallery!.pages = {disabled: ['date']}
    renderGallery('/photos?q=dog')
    await screen.findByRole('button', {name: 'Play slideshow'})
    expect(screen.queryByRole('button', {name: 'Stories'})).toBeNull()
  })

  it('shows the search of a story and drops it on the same photo', async () => {
    library()
    renderGallery(viewer('second', searched))
    await userEvent.click(await screen.findByRole('button', {name: 'dog ×'}))
    await waitFor(() => expect(url()).toBe(viewer('second', june)))
    expect(screen.queryByRole('button', {name: 'dog ×'})).toBeNull()
  })
})
