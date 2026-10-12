import { render, screen, waitFor } from '@testing-library/react'
import { MemoryRouter, Route, Routes, useLocation } from 'react-router-dom'
import { beforeAll, describe, expect, it } from 'vitest'
import { page, userEvent } from 'vitest/browser'

import { AppContextProvider } from '../AppContext'
import { AppRoutes } from '../AppRoutes'
import LoadDatabaseAndEvents from '../init/LoadDatabaseAndEvents'
import { useEntryStore } from '../store/entry-store'
import { useSearchStore } from '../store/search-store'
import { useSingleViewStore } from '../store/single-view-store'
import { imageEntry } from '../test/fixtures'
import { MediaView } from './MediaView'

const summer = () => imageEntry({
  id: 'aaaaaaaaaaaaaaaaaaaaaaaa000001',
  shortId: 'aaaaaaaaaaaa',
  tags: ['summer'],
  files: [{index: 'm', filename: 'summer.jpg', size: 1, type: 'image'}],
})

const winter = () => imageEntry({
  id: 'bbbbbbbbbbbbbbbbbbbbbbbb000002',
  shortId: 'bbbbbbbbbbbb',
  tags: ['winter'],
  files: [{index: 'm', filename: 'winter.jpg', size: 1, type: 'image'}],
})

const Loc = () => <output aria-label="loc">{useLocation().pathname}</output>

describe('media view', () => {
  beforeAll(async () => { await page.viewport(1400, 900) })

  it.fails('RV102: /view/:id shows the entry even when the persisted query does not match it', async () => {
    window.__homeGallery = {disabled: ['database', 'events', 'serverEvents'], entries: [summer(), winter()]}
    useSearchStore.setState({query: {type: 'query', value: 'tag:winter'}})
    render(
      <MemoryRouter initialEntries={['/view/aaaaaaaaaaaa']}>
        <AppContextProvider><LoadDatabaseAndEvents><AppRoutes /></LoadDatabaseAndEvents></AppContextProvider>
      </MemoryRouter>,
    )
    await waitFor(() => expect(screen.getAllByRole('img', {name: 'summer.jpg'}).length).toBeGreaterThan(0), {timeout: 3000})
  })

  it.fails('RV103: typing after clicking a suggested tag chip does not trigger viewer shortcuts', async () => {
    const entries = [summer(), winter()]
    useEntryStore.getState().setAllEntries(entries)
    useEntryStore.getState().setEntries(entries)
    useSingleViewStore.setState({showDetails: true})
    window.__homeGallery = {disabled: []}
    render(
      <MemoryRouter initialEntries={['/view/aaaaaaaaaaaa']}>
        <Routes>
          <Route path="/view/:id" element={<MediaView />} />
          <Route path="*" element={<p>left the viewer</p>} />
        </Routes>
        <Loc />
      </MemoryRouter>,
    )
    await userEvent.click(await screen.findByRole('button', {name: 'Edit tags'}))
    await screen.findByRole('dialog')
    await userEvent.click(screen.getByTitle("Click to tag 'winter'"))
    await userEvent.keyboard('cafe')
    await new Promise(r => setTimeout(r, 300))
    expect(screen.getByLabelText('loc').textContent).toBe('/view/aaaaaaaaaaaa')
    expect(screen.queryByRole('dialog')).not.toBeNull()
  })
})
