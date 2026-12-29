/** An admin extends a selection to its moment and moves it into a folder or Trash in one tap. */
import { screen, waitFor, within } from '@testing-library/react'
import { afterEach, describe, expect, it } from 'vitest'
import { page, userEvent } from 'vitest/browser'
import { http, HttpResponse } from 'msw'
import { sameMoment } from '../list/moments'
import { check, findTile, menuAction, renderGallery } from '../test/gallery'
import { imageEntry, item, searchPage } from '../test/fixtures'
import { worker } from '../test/server'

const at = (id: string, date: string) => item({id, date: `2026-05-${date}:00.000Z`})
const items = [at('evening', '17T20:00'), at('morning', '18T09:00'), at('noon', '18T13:00'),
  at('late', '18T17:01'), at('night', '18T23:30'), at('midnight', '19T00:30')]
const status = () => document.querySelector('.selection-actions [role="status"]')?.textContent
const moment = (...ids: string[]) => [...sameMoment(items, new Set(ids))].sort()

describe('same moment', () => {
  it('joins gaps of at most four hours in both directions and over midnight', () => {
    expect(moment('noon')).toEqual(['morning', 'noon'])
    expect(moment('midnight')).toEqual(['midnight', 'night'])
    expect(moment('late', 'morning')).toEqual(['late', 'morning', 'noon'])
    expect(moment()).toEqual([])
  })

  it('reads the date, not the order of the list, and keeps a selected photo without a date', () => {
    const undated = item({id: 'undated', date: ''})
    expect([...sameMoment([undated, ...items].reverse(), new Set(['undated', 'morning']))].sort())
      .toEqual(['morning', 'noon', 'undated'])
  })
})

describe('moving a selection', () => {
  afterEach(async () => { await page.viewport(1000, 700) })

  async function select(move = true) {
    window.__homeGallery = {searchQuery: '', searchPage: searchPage(items),
      user: {username: 'anna', admin: true, move, trashDays: 180}}
    const moves: string[] = []
    worker.use(
      http.get('*/api/move', () => HttpResponse.json(['Camera', 'Trips/Prague'])),
      http.post('*/api/move', async ({request}) => {
        moves.push(await request.text())
        return moves.length === 1 && moves[0].startsWith('folder=Camera')
          ? HttpResponse.json({error: {message: 'Could not move: noon.jpg is no longer there'}}, {status: 409})
          : new HttpResponse(null, {status: 204})
      }))
    await page.viewport(390, 844)
    renderGallery('/photos?q=')
    await findTile('noon')
    await menuAction('Select photos')
    await userEvent.click(check('noon')!)
    await userEvent.click(screen.getByRole('button', {name: 'Select event'}))
    expect(status()).toBe('2 selected')
    return moves
  }
  const open = async () => {
    await userEvent.click(screen.getByRole('button', {name: 'Move or delete'}))
    return within(await screen.findByRole('complementary', {name: 'Move panel'}))
  }

  it('names a new folder after the first day and says what moved', async () => {
    const moves = await select()
    const panel = await open()
    const name = panel.getByRole<HTMLInputElement>('textbox', {name: 'New folder'})
    expect(name.value).toBe('2026-05-18')
    await userEvent.click(panel.getByRole('button', {name: 'New folder'}))
    await waitFor(() => expect(status()).toBe('2 photos moved to 2026-05-18'))
    expect(moves).toEqual(['folder=2026-05-18&id=noon&id=morning'])
    expect(screen.queryByRole('complementary')).toBeNull()
    await userEvent.click(check('late')!)
    expect(status()).toBe('1 selected')
  })

  it('keeps the selection when the panel closes or the move is refused', async () => {
    const moves = await select()
    let panel = await open()
    await userEvent.click(panel.getByRole('button', {name: 'Close Move'}))
    expect(status()).toBe('2 selected')
    panel = await open()
    for (const row of ['Trash', 'Camera', 'Trips/Prague'])
      expect((await panel.findByRole('button', {name: row})).getBoundingClientRect().height).toBeGreaterThanOrEqual(48)
    await userEvent.click(panel.getByRole('button', {name: 'Camera'}))
    expect((await panel.findByRole('alert')).textContent).toBe('Could not move: noon.jpg is no longer there')
    expect(panel.getByText('2 photos selected')).toBeTruthy()
    await userEvent.click(panel.getByRole('button', {name: 'Trash'}))
    await waitFor(() => expect(status()).toBe('2 photos moved to Trash, to be deleted after 180 days'))
    expect(moves[1]).toBe('folder=Trash&id=noon&id=morning')
  })

  it('offers neither Move nor Trash to anyone else', async () => {
    await select(false)
    expect(screen.queryByRole('button', {name: 'Move or delete'})).toBeNull()
    await userEvent.click(screen.getByRole('button', {name: 'Done'}))
    await userEvent.click(screen.getByRole('button', {name: 'Settings'}))
    expect(screen.queryByRole('button', {name: 'Trash'})).toBeNull()
  })

  it('offers Details, and nothing the server refuses, for a photo in Trash', async () => {
    window.__homeGallery = {searchQuery: '', searchPage: searchPage([]), user: {username: 'ana', admin: true},
      sources: [{indexName: 'Camera roll', downloadable: true}]}
    worker.use(http.get('*/api/entry/:id', () => HttpResponse.json(imageEntry({id: 'gone', inTrash: true, deletedAfter: '2027-06-22',
      comments: [{id: 'c1', date: '2024-06-02T10:00:00.000Z', text: 'the cake', own: true}]}))))
    // A query makes Show photos around this time possible; one that is not Trash leaves the tools to the entry.
    renderGallery('/view/gone?q=sea')
    const tools = within(await screen.findByRole('toolbar', {name: 'Tools'}))
    expect(await tools.findByRole('button', {name: 'Details, 1 comment'})).toBeTruthy()
    expect(tools.queryByRole('link', {name: 'Download'})).toBeNull()
    expect(screen.getByText('the cake')).toBeTruthy()
    expect(screen.getByText(/^Will be deleted after 22 .*2027$/)).toBeTruthy()
    for (const name of ['Share', 'Edit tags', 'Similar', 'Delete', 'Show photos around this time'])
      expect(screen.queryByRole('button', {name})).toBeNull()
    expect(screen.queryByRole('link', {name: 'Use as my picture'})).toBeNull()
    expect(screen.queryByRole('textbox', {name: 'Add a comment'})).toBeNull()
  })

  it('offers Put back first and Move out of Trash for a selection in Trash, not Edit tags, Download or Trash again', async () => {
    const moves: string[] = []
    worker.use(http.post('*/api/move', async ({request}) => {
      moves.push(await request.text())
      return moves.length === 1
        ? HttpResponse.json({error: {message: 'Could not put back: gone.jpg exists. Use Move to choose a folder.'}}, {status: 409})
        : new HttpResponse(null, {status: 204})
    }))
    window.__homeGallery = {searchQuery: 'path:"Trash"',
      searchPage: {...searchPage([item({id: 'gone-1'}), item({id: 'gone-2'})]), inTrash: true},
      user: {username: 'ana', admin: true, move: true}, sources: [{indexName: 'Camera roll', downloadable: true}]}
    renderGallery('/photos?q=path%3A%22Trash%22')
    await menuAction('Select photos')
    const actionButtons = [...document.querySelectorAll('.selection-actions > div:nth-child(2) button')].map(b => b.textContent)
    expect(actionButtons.slice(0, 2)).toEqual(['Put back', 'Move'])
    await userEvent.click(await findTile('gone-1'))
    await userEvent.click(await findTile('gone-2'))
    for (const name of ['Edit tags', 'Download'])
      expect(screen.queryByRole('button', {name})).toBeNull()
    await userEvent.click(screen.getByRole('button', {name: 'Put back'}))
    expect((await screen.findByRole('alert')).textContent).toBe('Could not put back: gone.jpg exists. Use Move to choose a folder.')
    expect(status()).toBe('2 selected')
    await userEvent.click(screen.getByRole('button', {name: 'Put back'}))
    await waitFor(() => expect(status()).toBe('2 photos put back'))
    expect(moves).toEqual(['restore=1&id=gone-1&id=gone-2', 'restore=1&id=gone-1&id=gone-2'])
    await userEvent.click(await findTile('gone-1'))
    await userEvent.click(screen.getByRole('button', {name: 'Move'}))
    const panel = within(await screen.findByRole('complementary', {name: 'Move panel'}))
    expect(panel.getByRole('button', {name: 'New folder'})).toBeTruthy()
    expect(panel.queryByRole('button', {name: 'Trash'})).toBeNull()
  })

  it('keeps every tool for a folder that somebody else named Trash', async () => {
    window.__homeGallery = {searchQuery: 'path:"Trash"', searchPage: searchPage([item({id: 'mine'})]),
      user: {username: 'ana', admin: true, move: true, trashDays: 180},
      sources: [{indexName: 'Camera roll', downloadable: true}]}
    renderGallery('/photos?q=path%3A%22Trash%22')
    await menuAction('Select photos')
    expect(screen.queryByText(/are deleted after/)).toBeNull()
    expect(screen.queryByRole('button', {name: 'Put back'})).toBeNull()
    await userEvent.click(await findTile('mine'))
    for (const name of ['Edit tags', 'Download'])
      expect(screen.getByRole('button', {name})).toBeTruthy()
    await userEvent.click(screen.getByRole('button', {name: 'Move or delete'}))
    const panel = within(await screen.findByRole('complementary', {name: 'Move panel'}))
    expect(panel.getByRole('button', {name: 'Trash'})).toBeTruthy()
  })

  it('says on the Trash screen that photos are deleted, and that an empty one is empty', async () => {
    window.__homeGallery = {searchQuery: 'path:"Trash"', searchPage: {...searchPage([]), inTrash: true},
      user: {username: 'anna', admin: true, move: true, trashDays: 180}}
    renderGallery('/photos?q=path%3A%22Trash%22')
    expect(await screen.findByText('Trash is empty.')).toBeTruthy()
    expect(screen.getByText('Photos here are deleted after 180 days. To keep one, select it and choose Put back or Move.')).toBeTruthy()
    expect(screen.queryByRole('button', {name: 'Clear search'})).toBeNull()
  })

  it('opens Trash from Settings', async () => {
    await select()
    await userEvent.click(screen.getByRole('button', {name: 'Done'}))
    await userEvent.click(screen.getByRole('button', {name: 'Settings'}))
    await userEvent.click(screen.getByRole('button', {name: 'Trash'}))
    await waitFor(() => expect(screen.getByLabelText('Current URL').textContent).toBe('/photos?q=path%3A%22Trash%22'))
  })
})
