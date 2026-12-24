/** Sharing makes a named, expiring public link first, then offers the ways to send it. */
import { screen, waitFor, within } from '@testing-library/react'
import { afterEach, expect, it, vi } from 'vitest'
import { page, userEvent } from 'vitest/browser'
import { http, HttpResponse } from 'msw'
import { renderGallery } from '../test/gallery'
import { imageEntry, item, searchPage } from '../test/fixtures'
import { worker } from '../test/server'

const link = {name: 'summer-lake', url: 'https://g.example/s/summer-lake', expires: '2027-01-23T10:00:00Z'}

afterEach(async () => { vi.restoreAllMocks(); await page.viewport(1000, 700) })

async function openShare(share?: typeof link, type: 'image' | 'video' = 'image', editable = true) {
  window.__homeGallery = {disabled: ['serverEvents'], searchQuery: '', searchPage: searchPage([item({id: 'one', type})]),
    user: {username: 'anna', editable}}
  let current = share
  const requests: string[] = []
  worker.use(
    http.get('*/api/entry/:id', () => HttpResponse.json({...imageEntry({id: 'one', type}), share: current})),
    http.post('*/api/links', async ({request}) => {
      requests.push(await request.text())
      if (requests.at(-1)!.includes('name=taken'))
        return HttpResponse.json({error: {message: 'the link name taken is taken'}}, {status: 409})
      current = link
      return HttpResponse.json(link, {status: 201})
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

it('creates a named link and then lists the ways to send it', async () => {
  await page.viewport(390, 844)
  const {panel, box, requests} = await openShare()
  await userEvent.fill(await panel.findByRole('textbox', {name: 'Link name, optional'}), 'taken')
  await userEvent.click(panel.getByRole('button', {name: 'Create link'}))
  expect((await panel.findByRole('alert')).textContent).toBe('the link name taken is taken')
  await userEvent.fill(panel.getByRole('textbox', {name: 'Link name, optional'}), 'summer-lake')
  await userEvent.selectOptions(panel.getByRole('combobox', {name: 'Link works for'}), '7')
  await userEvent.click(panel.getByRole('button', {name: 'Create link'}))
  expect((await panel.findByRole<HTMLInputElement>('textbox', {name: 'Link'})).value).toBe(link.url)
  expect(requests).toEqual(['name=taken&days=30&photo=one', 'name=summer-lake&days=7&photo=one'])
  const encoded = encodeURIComponent(link.url)
  expect(panel.getAllByRole('link').map(row => [row.textContent, row.getAttribute('href')])).toEqual([
    ['WhatsApp', `https://wa.me/?text=${encoded}`],
    ['Facebook', `https://www.facebook.com/sharer/sharer.php?u=${encoded}`],
    ['X', `https://x.com/intent/post?url=${encoded}`],
    ['Email', `mailto:?subject=A%20photo%20for%20you&body=${encoded}`]])
  for (const row of panel.getAllByRole('link')) expect(row.getBoundingClientRect().height).toBeGreaterThanOrEqual(48)
  expect(panel.getByRole('link', {name: 'WhatsApp'}).getBoundingClientRect().top)
    .toBe(panel.getByRole('link', {name: 'Facebook'}).getBoundingClientRect().top)
  expect(screen.getByRole('toolbar').getBoundingClientRect().bottom).toBeLessThanOrEqual(box().top)
  expect(panel.getByText('Works until 23 Jan 2027.')).toBeTruthy()
  expect(box().width).toBe(390)
  expect(box().bottom).toBeLessThanOrEqual(844)
})

it('copies the link, and shows how to copy it by hand when the browser refuses', async () => {
  const {panel} = await openShare(link)
  const write = vi.spyOn(navigator.clipboard, 'writeText').mockResolvedValueOnce().mockRejectedValueOnce(new Error('denied'))
  await userEvent.click(await panel.findByRole('button', {name: 'Copy link'}))
  expect((await panel.findByRole('status')).textContent).toBe('Link copied.')
  expect(write).toHaveBeenCalledWith(link.url)
  await userEvent.click(panel.getByRole('button', {name: 'Copy link'}))
  await waitFor(() => expect(panel.getByRole('status').textContent).toBe('Could not copy. Select the link above and copy it.'))
})

it('offers the share menu of the device only where the browser has one', async () => {
  const share = vi.fn().mockRejectedValue(new Error('cancelled'))
  Object.defineProperty(navigator, 'share', {configurable: true, value: share})
  try {
    const {panel} = await openShare(link)
    await userEvent.click(await panel.findByRole('button', {name: 'Share with an app'}))
    expect(share).toHaveBeenCalledWith({url: link.url})
    expect(panel.queryByRole('alert')).toBeNull()
  } finally { delete (navigator as {share?: unknown}).share }
})

it('stops sharing after a question and returns to the form', async () => {
  const {panel, requests} = await openShare(link, 'video')
  const confirm = vi.spyOn(window, 'confirm').mockReturnValueOnce(false).mockReturnValueOnce(true)
  await userEvent.click(await panel.findByRole('button', {name: 'Stop sharing'}))
  expect(requests).toEqual([])
  await userEvent.click(panel.getByRole('button', {name: 'Stop sharing'}))
  expect(confirm).toHaveBeenCalledWith('Stop sharing? The link stops working for everyone.')
  expect(await panel.findByRole('button', {name: 'Create link'})).toBeTruthy()
  expect(panel.getByText('Anyone with the link can see this video, without an account.')).toBeTruthy()
  expect(requests).toEqual(['stop summer-lake'])
})

it('gives an account the gallery cannot save the photo address', async () => {
  const {panel} = await openShare(undefined, 'image', false)
  expect((await panel.findByRole<HTMLInputElement>('textbox', {name: 'Link'})).value).toMatch(/\/view\/one$/)
  expect(panel.getByRole('button', {name: 'Copy link'})).toBeTruthy()
  expect(panel.getByText('Only people who can open this gallery can open the link.')).toBeTruthy()
  expect(panel.queryByRole('button', {name: 'Create link'})).toBeNull()
})
