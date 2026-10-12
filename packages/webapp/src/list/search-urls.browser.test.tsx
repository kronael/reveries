import { render, screen, waitFor } from '@testing-library/react'
import { MemoryRouter, Route, Routes } from 'react-router-dom'
import { beforeAll, describe, expect, it } from 'vitest'
import { page, userEvent } from 'vitest/browser'

import { AppContextProvider } from '../AppContext'
import { useEntryStore } from '../store/entry-store'
import { useSearchStore } from '../store/search-store'
import { Tags } from '../tags/Tags'
import { Boundary } from '../test/boundary'
import { imageEntry } from '../test/fixtures'
import { SearchView } from './Search'

const renderSearch = () => render(
  <Boundary>
    <MemoryRouter initialEntries={['/search/start']}>
      <AppContextProvider>
        <Routes>
          <Route path="/search/:term" element={<SearchView />} />
          <Route path="*" element={<p>fell through to catch-all</p>} />
        </Routes>
      </AppContextProvider>
    </MemoryRouter>
  </Boundary>,
)

const submit = async (term: string) => {
  const input = await screen.findByRole('textbox', {name: 'Search media'})
  await userEvent.fill(input, term)
  await userEvent.click(screen.getByRole('button', {name: 'Search'}))
}

const query = () => useSearchStore.getState().query

describe('search URLs', () => {
  beforeAll(async () => { await page.viewport(1400, 900) })

  for (const term of ['100%', '50% off']) {
    it.fails(`RV101: searching for ${term} does not crash the app`, async () => {
      renderSearch()
      await submit(term)
      await new Promise(r => setTimeout(r, 300))
      expect(screen.queryByRole('alert')?.textContent ?? '').toBe('')
      await waitFor(() => expect(query()).toEqual({type: 'query', value: term}))
    })
  }

  it.fails('RV117: a term containing a slash stays a search', async () => {
    renderSearch()
    await submit('a/b')
    await new Promise(r => setTimeout(r, 300))
    expect(screen.queryByText('fell through to catch-all')).toBeNull()
    expect(query()).toEqual({type: 'query', value: 'a/b'})
  })

  for (const term of ['c#sharp', 'what?x=1']) {
    it.fails(`RV117: a term containing # or ? is searched whole: ${term}`, async () => {
      renderSearch()
      await submit(term)
      await new Promise(r => setTimeout(r, 300))
      expect(query()).toEqual({type: 'query', value: term})
    })
  }

  it.fails('RV117: the Tags page can open a tag containing a slash', async () => {
    useEntryStore.getState().addEntries([imageEntry({tags: ['trip/2020']})])
    render(
      <Boundary>
        <MemoryRouter initialEntries={['/tags']}>
          <AppContextProvider>
            <Routes>
              <Route path="/tags" element={<Tags />} />
              <Route path="/search/:term" element={<SearchView />} />
              <Route path="*" element={<p>fell through to catch-all</p>} />
            </Routes>
          </AppContextProvider>
        </MemoryRouter>
      </Boundary>,
    )
    await userEvent.click(await screen.findByRole('link', {name: /trip\/2020/}))
    await new Promise(r => setTimeout(r, 300))
    expect(screen.queryByText('fell through to catch-all')).toBeNull()
    expect(query()).toEqual({type: 'query', value: 'tag:trip/2020'})
  })
})
