import { render, screen, waitFor } from '@testing-library/react'
import { MemoryRouter, useLocation } from 'react-router-dom'
import { describe, expect, it } from 'vitest'
import { userEvent } from 'vitest/browser'

import AppLoading from '../init/AppLoading'
import { imageEntry } from '../test/fixtures'
import { List } from './List'
import { FluentList } from './FluentList'

const Location = () => <output aria-label="Current location">{useLocation().pathname}</output>

describe('gallery elements', () => {
  it('renders useful loading, error, and empty states', () => {
    const loading = render(<AppLoading state={{isLoading: true, hasError: false}} />)
    expect(screen.getByRole('status').textContent).toContain('Your Home Gallery is loading')
    loading.unmount()

    const error = render(<AppLoading state={{isLoading: false, hasError: true}} />)
    expect(screen.getByRole('alert').textContent).toBe('The app could not be loaded')
    error.unmount()

    render(<MemoryRouter><List /></MemoryRouter>)
    expect(screen.getByRole('status').textContent).toBe('No media found')
  })

  it('opens a real gallery cell with the keyboard', async () => {
    const entry = imageEntry()
    const rows = [{
      top: 0,
      height: 160,
      columns: [{width: 240, height: 160, item: entry, index: 0}],
    }]

    render(
      <MemoryRouter>
        <FluentList rows={rows} padding={8} />
        <Location />
      </MemoryRouter>,
    )
    const cell = screen.getByRole('button', {name: 'Open Trips/Summer image.jpg'})
    cell.focus()
    await userEvent.keyboard('{Enter}')
    await waitFor(() => expect(screen.getByLabelText('Current location').textContent).toBe('/view/image-000000'))
  })
})
