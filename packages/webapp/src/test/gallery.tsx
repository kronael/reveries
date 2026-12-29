import { render, screen } from '@testing-library/react'
import { AppContextProvider } from '../AppContext'
import { AppRoutes } from '../AppRoutes'
import { navigate, useLocation } from '../history'
import { userEvent } from 'vitest/browser'
import { vi } from 'vitest'

function Location() {
  const location = useLocation()
  return <output aria-label="Current URL">{location.pathname}{location.search}</output>
}

const router = {
  navigate: (to: string | -1) => to === -1
    ? new Promise(resolve => { window.addEventListener('popstate', resolve, {once: true}); navigate(-1) })
    : navigate(to),
}

export function renderGallery(path = '/') {
  navigate(path, {replace: true})
  return {...render(<AppContextProvider><AppRoutes /><Location /></AppContextProvider>), router}
}

const tileSelector = (match: string) =>
  `button[data-photo${match}], [data-photo${match}] > button[aria-label^="Open "]`

export const tile = (id: string) => document.querySelector<HTMLButtonElement>(tileSelector(`="${id}"`))

export const tiles = (prefix: string) =>
  Array.from(document.querySelectorAll<HTMLButtonElement>(tileSelector(`^="${prefix}"`)))

/** The check circle of a tile, which is named by its date like the tile. */
export const check = (id: string) =>
  document.querySelector<HTMLButtonElement>(`[data-photo="${id}"] > button[aria-label^="Select "]`)

export const findTile = (id: string) => vi.waitFor(() => {
  const button = tile(id)
  if (!button) throw new Error(`No tile ${id}`)
  return button
})

export async function menuAction(name: string | RegExp) {
  const actions = screen.queryByRole('button', {name: 'Actions'})
  if (actions) await userEvent.click(actions)
  await userEvent.click(await screen.findByRole('button', {name}))
}
