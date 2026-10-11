import { render, screen, waitFor } from '@testing-library/react'
import { HttpResponse, delay, http } from 'msw'
import { MemoryRouter, useLocation } from 'react-router-dom'
import { useEffect } from 'react'
import { describe, expect, it } from 'vitest'
import { userEvent } from 'vitest/browser'

import { AppContextProvider } from '../AppContext'
import { SearchInput } from '../navbar/SearchInput'
import { useEntryStore } from '../store/entry-store'
import { useSearchStore } from '../store/search-store'
import { imageEntry, semanticEmbedding } from '../test/fixtures'
import { worker } from '../test/server'
import { useSearchFilter } from './useSearchFilter'

const SearchHarness = () => {
  const location = useLocation()
  const search = useSearchStore(state => state.search)
  const entries = useEntryStore(state => state.entries)
  useSearchFilter()

  useEffect(() => {
    const match = location.pathname.match(/^\/search\/(.*)$/)
    search(match ? {type: 'query', value: decodeURIComponent(match[1])} : {type: 'none'})
  }, [location.pathname])

  return (
    <>
      <SearchInput focus={false} />
      <output aria-label="Search results">{entries.map(entry => entry.files[0].filename).join(',')}</output>
    </>
  )
}

const renderSearch = () => render(
  <MemoryRouter>
    <AppContextProvider><SearchHarness /></AppContextProvider>
  </MemoryRouter>,
)

const submitSearch = async (term: string) => {
  const input = screen.getByRole('textbox', {name: 'Search media'})
  await userEvent.fill(input, term)
  await userEvent.click(screen.getByRole('button', {name: 'Search'}))
}

describe('search flow', () => {
  it('uses semantic search for bare text and local keyword search for fields', async () => {
    const requests: string[] = []
    worker.use(http.post('*/text-embed', async ({request}) => {
      const body = await request.json() as {text: string}
      requests.push(body.text)
      return HttpResponse.json({model: 'siglip', version: 'fixture-v1', data: [1, 0]})
    }))
    useEntryStore.getState().addEntries([
      imageEntry({id: 'semantic-hit', files: [{index: 'main', filename: 'semantic.jpg', size: 1, type: 'image'}], tags: ['other'], semanticEmbedding: semanticEmbedding([1, 0])}),
      imageEntry({id: 'keyword-hit', files: [{index: 'main', filename: 'keyword.jpg', size: 1, type: 'image'}], tags: ['summer'], semanticEmbedding: semanticEmbedding([0, 1])}),
    ])

    renderSearch()
    await screen.findByRole('textbox', {name: 'Search media'})
    await submitSearch('sunset beach')
    await waitFor(() => expect(screen.getByLabelText('Search results').textContent).toBe('semantic.jpg'))
    expect(requests).toEqual(['sunset beach'])

    await submitSearch('tag:summer')
    await waitFor(() => expect(screen.getByLabelText('Search results').textContent).toBe('keyword.jpg'))
    expect(requests).toEqual(['sunset beach'])
  })

  it('ignores a slow stale search result', async () => {
    worker.use(http.post('*/text-embed', async ({request}) => {
      const {text} = await request.json() as {text: string}
      if (text === 'slow') {
        await delay(250)
        return HttpResponse.json({model: 'siglip', version: 'fixture-v1', data: [1, 0]})
      }
      return HttpResponse.json({model: 'siglip', version: 'fixture-v1', data: [0, 1]})
    }))
    useEntryStore.getState().addEntries([
      imageEntry({id: 'slow-hit', files: [{index: 'main', filename: 'slow.jpg', size: 1, type: 'image'}], semanticEmbedding: semanticEmbedding([1, 0])}),
      imageEntry({id: 'fast-hit', files: [{index: 'main', filename: 'fast.jpg', size: 1, type: 'image'}], semanticEmbedding: semanticEmbedding([0, 1])}),
    ])

    renderSearch()
    await screen.findByRole('textbox', {name: 'Search media'})
    await submitSearch('slow')
    await submitSearch('fast')
    await waitFor(() => expect(screen.getByLabelText('Search results').textContent).toBe('fast.jpg'))
    await delay(350)
    expect(screen.getByLabelText('Search results').textContent).toBe('fast.jpg')
  })

  it('shows semantic failure and recovers on the next search', async () => {
    worker.use(http.post('*/text-embed', async ({request}) => {
      const {text} = await request.json() as {text: string}
      if (text === 'broken') {
        return HttpResponse.json({error: {message: 'embedding service unavailable'}}, {status: 503})
      }
      return HttpResponse.json({model: 'siglip', version: 'fixture-v1', data: [1, 0]})
    }))
    useEntryStore.getState().addEntries([
      imageEntry({files: [{index: 'main', filename: 'recovered.jpg', size: 1, type: 'image'}], semanticEmbedding: semanticEmbedding([1, 0])}),
    ])

    renderSearch()
    await screen.findByRole('textbox', {name: 'Search media'})
    await submitSearch('broken')
    expect((await screen.findByRole('alert')).textContent).toContain('Semantic search failed: embedding service unavailable')
    expect(screen.getByLabelText('Search results').textContent).toBe('')

    await submitSearch('working')
    await waitFor(() => expect(screen.queryByRole('alert')).toBeNull())
    await waitFor(() => expect(screen.getByLabelText('Search results').textContent).toBe('recovered.jpg'))
  })
})
