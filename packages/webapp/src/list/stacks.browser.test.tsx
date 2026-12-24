/** Near-identical shots share one tile, and no photo becomes unreachable. */
import { screen, waitFor } from '@testing-library/react'
import { afterEach, expect, it } from 'vitest'
import { page, userEvent } from 'vitest/browser'
import { http, HttpResponse } from 'msw'
import { findTile, menuAction, renderGallery, tile } from '../test/gallery'
import { imageEntry, item, searchPage } from '../test/fixtures'
import { worker } from '../test/server'

afterEach(async () => { await page.viewport(1000, 700) })

function seed(total = 5) {
  const items = [item({id: 'first'}), item({id: 'shot-1'}), item({id: 'shot-2', burst: true, play: 3}),
    item({id: 'shot-3', burst: true, play: 1}), item({id: 'last'})]
  window.__homeGallery = {disabled: ['serverEvents'], searchQuery: '', searchPage: searchPage(items, 0, total)}
  worker.use(http.get('*/api/search.json', () => HttpResponse.json(searchPage(items, 0, total))),
    http.get('*/api/entry/:id', ({params}) => HttpResponse.json(imageEntry({id: String(params.id)}))))
}
const shown = () => Array.from(document.querySelectorAll<HTMLElement>('[data-photo]'), node => node.dataset.photo)

it.each([[390, 844], [1000, 700]])('folds a burst under its best photo and opens it in place at %i px', async (width, height) => {
  await page.viewport(width, height)
  seed()
  renderGallery('/photos?q=')
  await findTile('shot-2')
  expect(shown()).toEqual(['first', 'shot-2', 'last'])
  expect(document.querySelector('.page-title')!.textContent).toContain('5 photos')
  const count = screen.getByRole('button', {name: 'Show all 3 similar photos'})
  const box = count.getBoundingClientRect()
  expect(Math.min(box.width, box.height)).toBeGreaterThanOrEqual(44)
  await userEvent.click(count)
  await waitFor(() => expect(shown()).toEqual(['first', 'shot-1', 'shot-2', 'shot-3', 'last']))
  expect(screen.queryByRole('button', {name: /similar photos/})).toBeNull()
})

it('returns to an opened burst with the viewed shot in focus', async () => {
  seed()
  renderGallery('/photos?q=')
  await userEvent.click(await screen.findByRole('button', {name: 'Show all 3 similar photos'}))
  await userEvent.click(await findTile('shot-3'))
  await screen.findByRole('button', {name: 'Next photo'})
  await userEvent.keyboard('{Escape}')
  await waitFor(() => expect(document.activeElement).toBe(tile('shot-3')))
  expect(shown()).toEqual(['first', 'shot-1', 'shot-2', 'shot-3', 'last'])
})

it('steps through every photo of a burst in the viewer and returns to its tile', async () => {
  seed()
  renderGallery('/photos?q=')
  await userEvent.click(await findTile('shot-2'))
  await userEvent.click(await screen.findByRole('button', {name: 'Next photo'}))
  await waitFor(() => expect(screen.getByLabelText('Current URL').textContent).toBe('/view/shot-3'))
  await userEvent.click(screen.getByRole('button', {name: 'Previous photo'}))
  await userEvent.click(screen.getByRole('button', {name: 'Previous photo'}))
  await waitFor(() => expect(screen.getByLabelText('Current URL').textContent).toBe('/view/shot-1'))
  await userEvent.keyboard('{Escape}')
  await waitFor(() => expect(tile('shot-2')).toBeTruthy())
})

it('shows every photo while photos are being selected', async () => {
  seed()
  renderGallery('/photos?q=')
  await findTile('shot-2')
  await menuAction('Select photos')
  await waitFor(() => expect(shown()).toEqual(['first', 'shot-1', 'shot-2', 'shot-3', 'last']))
})
