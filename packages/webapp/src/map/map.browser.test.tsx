import { render, screen } from '@testing-library/react'
import { MemoryRouter, Route, Routes } from 'react-router-dom'
import { beforeAll, describe, expect, it } from 'vitest'
import { page } from 'vitest/browser'

import { AppContextProvider } from '../AppContext'
import { Boundary } from '../test/boundary'
import { Map } from './Map'

const renderMap = (url: string) => render(
  <Boundary>
    <style>{'.w-screen{width:600px}.h-screen{height:400px}'}</style>
    <MemoryRouter initialEntries={[url]}>
      <AppContextProvider>
        <Routes>
          <Route path="/map" element={<Map />} />
        </Routes>
      </AppContextProvider>
    </MemoryRouter>
  </Boundary>,
)

describe('map route', () => {
  beforeAll(async () => { await page.viewport(1400, 900) })

  it.fails('RV166: /map?lat=abc&lng=16.6 does not blank the app', async () => {
    renderMap('/map?lat=abc&lng=16.6')
    await new Promise(r => setTimeout(r, 1000))
    expect(screen.queryByRole('alert')?.textContent ?? '').toBe('')
    expect(screen.queryByRole('textbox', {name: 'Search media'})).not.toBeNull()
  })
})
