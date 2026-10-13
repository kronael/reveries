import { render, screen } from '@testing-library/react'
import { MemoryRouter, useLocation } from 'react-router-dom'
import { AppContextProvider } from '../AppContext'
import { AppRoutes } from '../AppRoutes'
import { userEvent } from 'vitest/browser'

function Location() {
  const location = useLocation()
  return <output aria-label="Current URL">{location.pathname}{location.search}</output>
}

export function renderGallery(path = '/') {
  return render(<MemoryRouter initialEntries={[path]}>
    <AppContextProvider><AppRoutes /><Location /></AppContextProvider>
  </MemoryRouter>)
}

export async function menuAction(name: string) {
  await userEvent.click(screen.getByRole('button', {name: 'Actions'}))
  await userEvent.click(screen.getByRole('button', {name}))
}
