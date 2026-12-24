/** Server pages remain contiguous; newer queries and resets win over late responses. */
import { render, screen, waitFor } from '@testing-library/react'
import { http, HttpResponse } from 'msw'
import { describe, expect, it } from 'vitest'
import { userEvent } from 'vitest/browser'
import { usePage } from './usePage'
import { item, searchPage } from '../test/fixtures'
import { worker } from '../test/server'

function Window({query = ''}: {query?: string}) {
  const {page, error, loading, reset, more, before, firstVisible} = usePage(query, 'photo-223', false)
  return <>
    <output aria-label="Loaded IDs">{page.items.map(item => item.id).join(',')}</output>
    <output aria-label="Window offset">{page.offset}</output>
    <output aria-label="Total">{page.total}</output>
    <output aria-label="First visible">{firstVisible.current}</output>
    {error && <p role="alert">{error}</p>}
    {loading && <p role="status">Loading</p>}
    <button onClick={() => void reset(23)}>Jump</button>
    <button onClick={() => void reset(200, 'photo-223')}>Around</button>
    <button onClick={() => void more()}>More</button>
    <button onClick={() => void before()}>Before</button>
  </>
}

function serverPages() {
  const requests: URLSearchParams[] = []
  worker.use(http.get('*/api/search.json', ({request}) => {
    const params = new URL(request.url).searchParams
    requests.push(params)
    const offset = params.has('around') ? 200 : Number(params.get('offset'))
    if (params.get('q') === 'id:photo-223') return HttpResponse.json(searchPage([item({id: 'photo-223'})]))
    const items = Array.from({length: Math.min(200, 500 - offset)}, (_, i) => item({id: `photo-${offset + i}`}))
    return HttpResponse.json(searchPage(items, offset, 500))
  }))
  return requests
}

describe('page window', () => {
  it('uses matching bootstrap without a catalogue fetch, then appends one page', async () => {
    const requests = serverPages()
    window.__homeGallery = {searchQuery: '', searchPage: searchPage(Array.from({length: 200}, (_, i) => item({id: `photo-${i}`})), 0, 500)}
    render(<Window />)
    expect(requests).toHaveLength(0)
    await userEvent.click(screen.getByRole('button', {name: 'More'}))
    await waitFor(() => expect(screen.getByLabelText('Loaded IDs').textContent?.split(',')).toHaveLength(400))
    expect(requests.map(params => params.get('offset'))).toEqual(['200'])
    expect(requests[0].get('limit')).toBe('200')
  })

  it('prepends only the missing items after a month jump at offset 23', async () => {
    serverPages()
    render(<Window />)
    await screen.findByText('200', {selector: 'output'})
    await userEvent.click(screen.getByRole('button', {name: 'Jump'}))
    await waitFor(() => expect(screen.getByLabelText('Window offset').textContent).toBe('23'))
    await userEvent.click(screen.getByRole('button', {name: 'Before'}))
    await waitFor(() => expect(screen.getByLabelText('Window offset').textContent).toBe('0'))
    const ids = screen.getByLabelText('Loaded IDs').textContent!.split(',')
    expect(ids).toHaveLength(223)
    expect(new Set(ids).size).toBe(223)
    expect(ids[222]).toBe('photo-222')
  })

  it('resolves around to the server page that holds the photo', async () => {
    const requests = serverPages()
    render(<Window />)
    await waitFor(() => expect(screen.getByLabelText('Window offset').textContent).toBe('200'))
    expect(screen.getByLabelText('Loaded IDs').textContent!.split(',')).toContain('photo-223')
    expect(requests[0].get('around')).toBe('photo-223')
  })

  it('rejects a mismatched bootstrap and ignores an older query response', async () => {
    let started = false
    let finish: (() => void) | undefined
    const slow = new Promise<void>(resolve => { finish = resolve })
    worker.use(http.get('*/api/search.json', async ({request}) => {
      const q = new URL(request.url).searchParams.get('q')!
      if (q === 'slow') { started = true; await slow }
      return HttpResponse.json(searchPage([item({id: q})]))
    }))
    window.__homeGallery = {searchQuery: 'wrong', searchPage: searchPage([item({id: 'wrong'})])}
    const {rerender} = render(<Window query="slow" />)
    await waitFor(() => expect(started).toBe(true))
    rerender(<Window query="new" />)
    await waitFor(() => expect(screen.getByLabelText('Loaded IDs').textContent).toBe('new'))
    finish!()
    await new Promise(resolve => setTimeout(resolve, 50))
    expect(screen.getByLabelText('Loaded IDs').textContent).toBe('new')
  })

  it('shows server parse errors without replacing them with an empty result', async () => {
    worker.use(http.get('*/api/search.json', () => new HttpResponse('unknown key: nope', {status: 400})))
    render(<Window query="nope:1" />)
    expect((await screen.findByRole('alert')).textContent).toContain('unknown key: nope')
  })
})

/** A deleted anchor near an old end restores the last valid page of the same query. */
it('clamps a missing anchor to a nonempty end page without broadening the query', async () => {
  const requests: URLSearchParams[] = []
  worker.use(http.get('*/api/search.json', ({request}) => {
    const params = new URL(request.url).searchParams
    requests.push(params)
    const offset = Number(params.get('offset'))
    return HttpResponse.json(searchPage(offset >= 10 ? [] : [item({id: 'survivor'})], offset, 10))
  }))
  render(<Window query="tag:summer" />)
  await userEvent.click(screen.getByRole('button', {name: 'Around'}))
  expect(await screen.findByLabelText('Loaded IDs')).toBeTruthy()
  await waitFor(() => expect(screen.getByLabelText('Loaded IDs').textContent).toBe('survivor'))
  expect(requests.every(params => params.get('q') === 'tag:summer')).toBe(true)
  await waitFor(() => expect(requests.some(params => params.get('offset') === '200' && params.has('around'))).toBe(true))
  await waitFor(() => expect(screen.queryByText('Loading')).toBeNull())
  expect(requests.at(-1)!.get('offset')).toBe('0')
  expect(requests.at(-1)!.has('around')).toBe(false)
})

/** Results that change their scope between two pages start over at the visible photo. */
it('reloads the list when description search returns between two pages', async () => {
  const photos = (prefix: string, count: number) => Array.from({length: count}, (_, index) => item({id: `${prefix}-${index}`}))
  window.__homeGallery = {searchQuery: '', searchPage: {...searchPage(photos('text', 200), 0, 300), notice: 'By text only.'}}
  const requests: string[] = []
  worker.use(http.get('*/api/search.json', ({request}) => {
    const params = new URL(request.url).searchParams
    requests.push(`${params.get('offset')} ${params.get('around') || ''}`)
    return HttpResponse.json(params.get('around') ? searchPage([...photos('all', 30), item({id: 'text-0'}), ...photos('rest', 169)], 200, 400) : searchPage(photos('late', 200), 200, 400))
  }))
  render(<Window />)
  await userEvent.click(screen.getByRole('button', {name: 'More'}))
  await waitFor(() => expect(screen.getByLabelText('Total').textContent).toBe('400'))
  expect(new Set(screen.getByLabelText('Loaded IDs').textContent!.split(',').map(id => id.split('-')[0]))).toEqual(new Set(['all', 'text', 'rest']))
  expect(screen.getByLabelText('First visible').textContent).toBe('230')
  expect(requests).toEqual(['200 ', '0 text-0'])
})

/** A pending fourth page cannot displace the current visible and focused pages. */
it('retains its safe six-hundred item window when focus conflicts with eviction', async () => {
  const items = Array.from({length: 600}, (_, index) => item({id: `photo-${index}`}))
  window.__homeGallery = {searchQuery: '', searchPage: searchPage(items, 0, 1000)}
  let finish: () => void = () => {}
  const response = new Promise<void>(resolve => { finish = resolve })
  const requests: string[] = []
  worker.use(http.get('*/api/search.json', async ({request}) => {
    requests.push(new URL(request.url).searchParams.get('offset')!)
    await response
    return HttpResponse.json(searchPage(Array.from({length: 200}, (_, index) =>
      item({id: `photo-${600 + index}`})), 600, 1000))
  }))
  function Photos() {
    const {page, loading, more, firstVisible} = usePage('', '', false)
    return <>
      <output aria-label="Count">{page.items.length}</output>
      <output aria-label="First">{page.items[0]?.id}</output>
      {loading && <p>Loading</p>}
      <button data-photo={page.items[0]?.id}>Old photo</button>
      <button onClick={() => { firstVisible.current = 500; void more() }}>More</button>
    </>
  }
  render(<Photos />)
  await userEvent.click(screen.getByRole('button', {name: 'More'}))
  const focused = screen.getByRole('button', {name: 'Old photo'})
  await userEvent.click(focused)
  finish()
  await waitFor(() => expect(screen.queryByText('Loading')).toBeNull())
  expect(screen.getByLabelText('Count').textContent).toBe('600')
  expect(screen.getByLabelText('First').textContent).toBe('photo-0')
  expect(document.activeElement).toBe(focused)
  expect(requests).toEqual(['600'])
})
