import { randomUUID } from 'node:crypto'
import { test, expect } from '@playwright/test'

for (const variant of ['root', 'prefix']) {
  test.describe(`durable tag flow at ${variant}`, () => {
    test.skip(process.env.LOCAL_MUTATIONS !== '1', 'requires a disposable local gallery')
    if (variant === 'prefix') test.use({ baseURL: process.env.PREFIX_REVERIES_URL })

    test('a saved UI edit reaches a second browser through SSE and survives reload', async ({ browser, page, request, baseURL }) => {
      const response = await request.get('api/database.json')
      expect(response.status()).toBe(200)
      const entry = (await response.json()).data[0]
      const tag = `browser-${randomUUID()}`
      const context = await browser.newContext({ baseURL })
      const second = await context.newPage()
      const errors = []
      for (const current of [page, second]) {
        current.on('console', message => {
          if (message.type() === 'error') errors.push(message.text())
        })
        current.on('pageerror', error => errors.push(String(error)))
      }
      try {
        const stream = second.waitForResponse(response => response.url().endsWith('/api/events/stream'))
        await Promise.all([page.goto(`view/${entry.id}`), second.goto(`view/${entry.id}`)])
        expect((await stream).status()).toBe(200)
        for (const current of [page, second]) {
          await current.getByRole('button', { name: 'Show media details' }).click()
          await expect(current.getByRole('button', { name: 'Edit tags' })).toBeVisible()
        }
        await page.getByRole('button', { name: 'Edit tags' }).click()
        await page.getByRole('textbox', { name: 'Tags' }).fill(tag)
        const saved = page.waitForResponse(response =>
          response.request().method() === 'POST' && response.url().endsWith('/api/events'))
        await page.getByRole('button', { name: 'Save Tags' }).click()
        expect((await saved).status()).toBe(201)
        await expect(page.getByRole('dialog')).toHaveCount(0)
        await expect(second.getByRole('button', { name: tag, exact: true })).toBeVisible()
        const projected = await request.get(`api/database.json?q=id:${entry.id}`)
        expect((await projected.json()).data[0].tags).toContain(tag)
        await second.reload()
        const details = second.getByRole('button', { name: 'Edit tags' })
        if (!(await details.isVisible()))
          await second.getByRole('button', { name: 'Show media details' }).click()
        await expect(second.getByRole('button', { name: tag, exact: true })).toBeVisible()
        expect(errors).toEqual([])
      } finally {
        await context.close()
        const removed = await request.post('api/events', { data: {
          type: 'userAction', id: randomUUID(), targetIds: [entry.id],
          actions: [{ action: 'removeTag', value: tag }],
        } })
        expect(removed.status()).toBe(201)
      }
    })
  })
}
