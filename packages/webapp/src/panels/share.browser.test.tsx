/** Sharing makes a public link with one tap, then shows it: its end is a tile and its last part a field. */
import { screen, waitFor, within } from '@testing-library/react'
import { afterEach, expect, it, vi } from 'vitest'
import { page, userEvent } from 'vitest/browser'
import { delay, http, HttpResponse } from 'msw'
import { renderGallery } from '../test/gallery'
import { imageEntry, item, searchPage } from '../test/fixtures'
import { worker } from '../test/server'

type Link = {name: string, url: string, expires?: string}
const address = (name: string, expires?: string): Link => ({name, url: `https://g.example/s/${name}`, expires})
const random = 'K3J9X2ABQ7MNP4RSTUVW2XYZ5A'
const inDays = (days: number) => new Date(Date.now() + days * 86_400_000).toISOString()

afterEach(async () => { vi.restoreAllMocks(); await page.viewport(1000, 700) })

async function openShare(share?: Link, type: 'image' | 'video' = 'image', signedIn = true) {
  window.__homeGallery = {searchQuery: '', searchPage: searchPage([item({id: 'one', type})]),
    user: signedIn ? {username: 'anna'} : undefined}
  let current = share
  const requests: string[] = []
  worker.use(
    http.get('*/api/entry/:id', () => HttpResponse.json({...imageEntry({id: 'one', type}), share: current})),
    http.post('*/api/links', async ({request}) => {
      requests.push(await request.text())
      current = address(random)
      return HttpResponse.json(current, {status: 201})
    }),
    http.post('*/api/links/:name', async ({request, params}) => {
      const body = await request.text()
      requests.push(`${params.name} ${body}`)
      const fields = new URLSearchParams(body)
      if (fields.get('name') === 'taken')
        return HttpResponse.json({error: {message: 'The link was not changed. Try again.'}}, {status: 500})
      await delay(100)
      const days = fields.get('days')
      current = days ? {...current!, expires: days === 'forever' ? undefined : inDays(Number(days))}
        : address(`${fields.get('name')}-abcd2345`, current!.expires)
      return HttpResponse.json(current)
    }),
    http.delete('*/api/links/:name', ({params}) => {
      requests.push(`stop ${params.name}`)
      current = undefined
      return new HttpResponse(null, {status: 204})
    }))
  renderGallery('/view/one')
  await userEvent.click(await screen.findByRole('button', {name: 'Share'}))
  const panel = await screen.findByRole('complementary', {name: 'Share panel'})
  return {panel: within(panel), box: () => panel.getBoundingClientRect(), requests}
}

type Panel = Awaited<ReturnType<typeof openShare>>['panel']
const lastPart = (panel: Panel) =>
  panel.findByRole<HTMLInputElement>('textbox', {name: 'Last part of the link'})
const chosen = (panel: Panel) =>
  panel.getAllByRole<HTMLInputElement>('radio').filter(tile => tile.checked).map(tile => tile.closest('label')!.textContent)
const spyClipboard = () => vi.spyOn(navigator.clipboard, 'writeText').mockResolvedValue()

it('makes the link with one tap and no form, then shows it whole with the ways to send it', async () => {
  await page.viewport(390, 844)
  const {panel, box, requests} = await openShare()
  expect(panel.getByText('Anyone with the link can see this photo, without an account.')).toBeTruthy()
  expect(panel.queryByRole('textbox')).toBeNull()
  expect(panel.queryByRole('radio')).toBeNull()
  await userEvent.click(panel.getByRole('button', {name: 'Create link'}))
  expect((await lastPart(panel)).value).toBe(random)
  expect(requests).toEqual(['photo=one'])
  expect(panel.getByText('g.example/s/')).toBeTruthy()
  expect(panel.getByText('Works until you stop it.')).toBeTruthy()
  expect(chosen(panel)).toEqual(['For ever'])
  const field = await lastPart(panel)
  expect(field.scrollWidth).toBeLessThanOrEqual(field.clientWidth)
  const encoded = encodeURIComponent(address(random).url)
  expect(panel.getAllByRole('link').map(row => [row.textContent, row.getAttribute('href')])).toEqual([
    ['WhatsApp', `https://wa.me/?text=${encoded}`],
    ['Facebook', `https://www.facebook.com/sharer/sharer.php?u=${encoded}`],
    ['X', `https://x.com/intent/post?url=${encoded}`],
    ['Email', `mailto:?subject=A%20photo%20for%20you&body=${encoded}`]])
  for (const row of panel.getAllByRole('link')) expect(row.getBoundingClientRect().height).toBeGreaterThanOrEqual(48)
  expect(panel.getByRole('link', {name: 'WhatsApp'}).getBoundingClientRect().top)
    .toBe(panel.getByRole('link', {name: 'Facebook'}).getBoundingClientRect().top)
  expect(screen.getByRole('toolbar').getBoundingClientRect().bottom).toBeLessThanOrEqual(box().top)
  expect(box().width).toBe(390)
  expect(box().bottom).toBeLessThanOrEqual(844)
})

it('ends the same link elsewhere with a tap on a tile, in one row on the narrowest phone', async () => {
  await page.viewport(320, 700)
  const {panel, requests} = await openShare(address(random))
  const field = await lastPart(panel)
  expect(field.scrollWidth).toBeLessThanOrEqual(field.clientWidth)
  const tiles = panel.getAllByRole('radio').map(tile => tile.closest('label')!)
  expect(tiles.map(tile => tile.textContent)).toEqual(['For ever', '1 year', '30 days', '7 days'])
  expect(new Set(tiles.map(tile => tile.getBoundingClientRect().top)).size).toBe(1)
  for (const tile of tiles) {
    expect(tile.getBoundingClientRect().height).toBeGreaterThanOrEqual(48)
    expect(tile.scrollWidth).toBeLessThanOrEqual(tile.clientWidth)
  }
  await userEvent.click(panel.getByText('30 days'))
  const day = new Intl.DateTimeFormat('en-GB', {day: 'numeric', month: 'long', year: 'numeric'})
  expect(await panel.findByText(`Works until ${day.format(new Date(inDays(30)))}.`)).toBeTruthy()
  expect(chosen(panel)).toEqual(['30 days'])
  await userEvent.click(panel.getByText('For ever'))
  expect(await panel.findByText('Works until you stop it.')).toBeTruthy()
  expect(requests).toEqual([`${random} days=30`, `${random} days=forever`])
})

it.each([[3, '7 days'], [23, '30 days'], [200, '1 year']])('chooses the tile that reaches an end %i days away, and a tap on it starts it again', async (days, tile) => {
  const {panel, requests} = await openShare(address('summer-abcd2345', inDays(days)))
  await lastPart(panel)
  expect(chosen(panel)).toEqual([tile])
  await userEvent.click(panel.getByText(tile))
  await waitFor(() => expect(requests).toHaveLength(1))
})

it('renames the link where its last part stands, keeping the old address away from Copy', async () => {
  const {panel, requests} = await openShare(address(random))
  const write = spyClipboard()
  const field = await lastPart(panel)
  expect(panel.getByText('You can type a name into the link. The old link then stops working, and letters after the name keep strangers out.')).toBeTruthy()
  await userEvent.fill(field, 'Léto u řeky!')
  // The tap that leaves the field copies the new address, not the one that is about to stop.
  await userEvent.click(panel.getByRole('button', {name: 'Copy link'}), {force: true})
  expect((await panel.findByRole('status')).textContent).toBe('The link changed. The new link is copied.')
  expect(write.mock.calls).toEqual([['https://g.example/s/leto-u-reky-abcd2345']])
  expect(requests).toEqual([`${random} name=leto-u-reky`])
  expect((await lastPart(panel)).value).toBe('leto-u-reky')
  expect(panel.getByText('-abcd2345')).toBeTruthy()
  await userEvent.click(panel.getByRole('button', {name: 'Copy link'}))
  expect(write).toHaveBeenCalledWith('https://g.example/s/leto-u-reky-abcd2345')
  await userEvent.fill(await lastPart(panel), 'winter')
  await userEvent.keyboard('{Enter}')
  await waitFor(() => expect(requests.at(-1)).toBe('leto-u-reky-abcd2345 name=winter'))
})

it('asks for no change when the last part is left as it was, empty or unusable', async () => {
  const {panel, requests} = await openShare(address('summer-abcd2345'))
  for (const typed of ['summer', 'SUMMER', '', '!!!']) {
    await userEvent.fill(await lastPart(panel), typed)
    await userEvent.keyboard('{Enter}')
    expect((await lastPart(panel)).value).toBe('summer')
  }
  expect(requests).toEqual([])
})

it('says why a name was not taken and shows the address that still works', async () => {
  const {panel} = await openShare(address(random))
  await userEvent.fill(await lastPart(panel), 'taken')
  await userEvent.keyboard('{Enter}')
  expect((await panel.findByRole('alert')).textContent).toBe('The link was not changed. Try again.')
  expect((await lastPart(panel)).value).toBe(random)
})

it('copies the link, and shows how to copy it by hand when the browser refuses', async () => {
  const {panel} = await openShare(address(random))
  const write = spyClipboard().mockResolvedValueOnce().mockRejectedValueOnce(new Error('denied'))
  await userEvent.click(await panel.findByRole('button', {name: 'Copy link'}))
  expect((await panel.findByRole('status')).textContent).toBe('Link copied.')
  expect(write).toHaveBeenCalledWith(address(random).url)
  await userEvent.click(panel.getByRole('button', {name: 'Copy link'}))
  await waitFor(() => expect(panel.getByRole('status').textContent).toBe('Could not copy. Select the link above and copy it.'))
})

it('offers the share menu of the device only where the browser has one', async () => {
  const share = vi.fn().mockRejectedValue(new Error('cancelled'))
  Object.defineProperty(navigator, 'share', {configurable: true, value: share})
  try {
    const {panel} = await openShare(address(random))
    await userEvent.click(await panel.findByRole('button', {name: 'Share with an app'}))
    expect(share).toHaveBeenCalledWith({url: address(random).url})
    expect(panel.queryByRole('alert')).toBeNull()
  } finally { delete (navigator as {share?: unknown}).share }
})

it('stops sharing after a question and returns to the one button', async () => {
  const {panel, requests} = await openShare(address(random), 'video')
  const confirm = vi.spyOn(window, 'confirm').mockReturnValueOnce(false).mockReturnValueOnce(true)
  await userEvent.click(await panel.findByRole('button', {name: 'Stop sharing'}))
  expect(requests).toEqual([])
  await userEvent.click(panel.getByRole('button', {name: 'Stop sharing'}))
  expect(confirm).toHaveBeenCalledWith('Stop sharing? The link stops working for everyone.')
  expect(await panel.findByRole('button', {name: 'Create link'})).toBeTruthy()
  expect(panel.getByText('Anyone with the link can see this video, without an account.')).toBeTruthy()
  expect(requests).toEqual([`stop ${random}`])
})

it('gives a visitor without an account the photo address', async () => {
  const {panel} = await openShare(undefined, 'image', false)
  expect((await panel.findByRole<HTMLInputElement>('textbox', {name: 'Link'})).value).toMatch(/\/view\/one$/)
  expect(panel.getByRole('button', {name: 'Copy link'})).toBeTruthy()
  expect(panel.getByText('Only people who can open this gallery can open the link.')).toBeTruthy()
  expect(panel.queryByRole('button', {name: 'Create link'})).toBeNull()
})
