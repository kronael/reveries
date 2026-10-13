/** Ordered result items keep the retained player's playback controls and timer. */
import { render, screen, waitFor } from '@testing-library/react'
import { MemoryRouter } from 'react-router-dom'
import { describe, expect, it } from 'vitest'
import { userEvent } from 'vitest/browser'
import { item } from '../test/fixtures'
import { CollectionPlayer } from './CollectionPlayer'

describe('ordered media player', () => {
  it('plays the provided order and advances after Play', async () => {
    const items = [item({id: 'second'}), item({id: 'first'})]
    render(<MemoryRouter><CollectionPlayer items={items} /></MemoryRouter>)
    expect(screen.getByRole('status').textContent).toContain('1 of 2: Photo 2024-06-01T12:00:00.000Z second')
    await userEvent.click(screen.getByRole('button', {name: 'Next'}))
    expect(screen.getByRole('status').textContent).toContain('2 of 2: Photo 2024-06-01T12:00:00.000Z first')
    await userEvent.click(screen.getByRole('button', {name: 'Play'}))
    await waitFor(() => expect(screen.getByRole('status').textContent).toContain('1 of 2:'), {timeout: 6000})
    await userEvent.click(screen.getByRole('button', {name: 'Pause'}))
    expect(screen.getByRole('button', {name: 'Play'})).toBeTruthy()
  }, 10000)
})
