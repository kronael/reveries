import { render, screen, waitFor } from '@testing-library/react'
import { MemoryRouter, Route, Routes, useLocation } from 'react-router-dom'
import { beforeAll, describe, expect, it } from 'vitest'
import { page, userEvent } from 'vitest/browser'

import { AppContextProvider } from '../AppContext'
import { useEntryStore } from '../store/entry-store'
import { useSearchStore } from '../store/search-store'
import { Tags } from '../tags/Tags'
import { imageEntry } from '../test/fixtures'

const Loc = () => {
  const location = useLocation()
  return <output aria-label="loc">{location.pathname}{location.search}</output>
}

describe('search box on pages that do not set a query', () => {
  beforeAll(async () => { await page.viewport(1400, 900) })

  it.fails('RV127: a search typed on the Tags page searches the whole library, whatever list was open before', async () => {
    useEntryStore.getState().addEntries([imageEntry({tags: ['summer']})])
    useSearchStore.setState({query: {type: 'year', value: '2024', query: ''}})
    render(
      <MemoryRouter initialEntries={['/tags']}>
        <AppContextProvider>
          <Routes>
            <Route path="/tags" element={<Tags />} />
            <Route path="*" element={<p>elsewhere</p>} />
          </Routes>
          <Loc />
        </AppContextProvider>
      </MemoryRouter>,
    )
    const input = await screen.findByRole('textbox', {name: 'Search media'})
    await userEvent.fill(input, 'tag:summer')
    await userEvent.click(screen.getByRole('button', {name: 'Search'}))
    await waitFor(() => expect(screen.getByLabelText('loc').textContent).not.toBe('/tags'))
    expect(screen.getByLabelText('loc').textContent).toBe('/search/tag:summer')
  })
})
