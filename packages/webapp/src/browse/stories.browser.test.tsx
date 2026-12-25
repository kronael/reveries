import { act, screen, waitFor } from '@testing-library/react'
import { describe, expect, it } from 'vitest'
import { userEvent } from 'vitest/browser'
import { http, HttpResponse } from 'msw'
import { renderGallery } from '../test/gallery'
import { item, suggested } from '../test/fixtures'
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
