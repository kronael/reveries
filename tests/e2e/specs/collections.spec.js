import { randomUUID } from 'node:crypto'
import { test, expect } from '@playwright/test'

for (const variant of ['root', 'prefix']) {
  test.describe(`collection flow at ${variant}`, () => {
    test.skip(process.env.LOCAL_MUTATIONS !== '1', 'requires a disposable local gallery')
    if (variant === 'prefix') test.use({ baseURL: process.env.PREFIX_REVERIES_URL })

    /** Creating and reordering a collection persists its order and updates another browser. */
    test('edit, play, reload and delete a saved collection across two browsers', async ({ browser, page, request, baseURL }) => {
      const database = await (await request.get('api/database.json')).json()
      const entries = database.data.slice(0, 2)
      expect(entries).toHaveLength(2)
      const name = `collection-${randomUUID()}`
      const context = await browser.newContext({ baseURL })
      const second = await context.newPage()
      let id
      try {
        await second.goto('collections')
        await expect(second.getByRole('heading', { name: 'Collections', exact: true })).toBeVisible()
        await page.goto('collections/new')
        await page.getByRole('textbox', { name: 'Name', exact: true }).fill(name)
        await page.getByRole('combobox', { name: 'Kind', exact: true }).selectOption('slideshow')
        for (const entry of entries)
          await page.getByRole('checkbox', { name: entry.files[0].filename, exact: true }).check()
        await page.getByRole('button', { name: 'Move item 2 up', exact: true }).click()
        const saved = page.waitForResponse(response => response.request().method() === 'PUT'
          && response.url().includes('/api/collections/'))
        await page.getByRole('button', { name: 'Save collection', exact: true }).click()
        const response = await saved
        expect(response.status()).toBe(200)
        const collection = await response.json()
        id = collection.id
        expect(collection.entryIds).toEqual([entries[1].id, entries[0].id])
        await expect(page.getByRole('heading', { name, exact: true })).toBeVisible()
        await expect(second.getByRole('link', { name, exact: true })).toBeVisible()
        const player = page.getByRole('region', { name: 'Collection player' })
        await expect(player.getByRole('status')).toHaveText(`1 of 2: ${entries[1].files[0].filename}`)
        await player.getByRole('button', { name: 'Next', exact: true }).click()
        await expect(player.getByRole('status')).toHaveText(`2 of 2: ${entries[0].files[0].filename}`)
        await player.getByRole('button', { name: 'Play', exact: true }).click()
        await expect(player.getByRole('status')).toHaveText(`1 of 2: ${entries[1].files[0].filename}`, { timeout: 7000 })
        await player.getByRole('button', { name: 'Pause', exact: true }).click()
        await page.reload()
        await expect(page.getByRole('list', { name: 'Collection members' }).getByRole('listitem')).toHaveText([
          entries[1].files[0].filename, entries[0].files[0].filename,
        ])
        await page.getByRole('button', { name: 'Edit collection', exact: true }).click()
        await page.getByRole('textbox', { name: 'Name', exact: true }).fill(`${name}-edited`)
        await page.getByRole('button', { name: 'Move item 1 down', exact: true }).click()
        await page.getByRole('button', { name: 'Save collection', exact: true }).click()
        await expect(page.getByRole('heading', { name: `${name}-edited`, exact: true })).toBeVisible()
        await expect(second.getByRole('link', { name: `${name}-edited`, exact: true })).toBeVisible()
        const missing = await request.put(`api/collections/${id}`, { data: {
          id, name: `${name}-edited`, kind: 'slideshow',
          entryIds: ['f'.repeat(40), entries[1].id, entries[0].id],
        } })
        expect(missing.status()).toBe(200)
        await expect(page.getByRole('list', { name: 'Collection members' })).toContainText('Missing media')
        await expect(player.getByRole('status')).toHaveText(`1 of 2: ${entries[1].files[0].filename}`)
        await page.getByRole('button', { name: 'Delete collection', exact: true }).click()
        await expect(second.getByRole('link', { name: `${name}-edited`, exact: true })).toHaveCount(0)
        expect((await request.get(`api/collections/${id}`)).status()).toBe(404)
      } finally {
        await context.close()
        if (id) expect((await request.delete(`api/collections/${id}`)).status()).toBe(200)
      }
    })
  })
}
