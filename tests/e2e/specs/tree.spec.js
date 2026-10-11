import { test, expect } from '@playwright/test'

test('tree objects contain the same ordered entries as the database', async ({ request }) => {
  const database = await request.get('api/database.json')
  expect(database.status()).toBe(200)
  const entries = (await database.json()).data
  const found = []
  const visit = async reference => {
    const response = await request.get(`api/database/tree/${reference}.json`)
    expect(response.status()).toBe(200)
    expect(response.headers()['content-type']).toContain('application/json')
    const object = await response.json()
    expect(object.type).toBe('home-gallery/database-tree@2.0')
    expect(object.hash).toMatch(/^[0-9a-f]{40}$/)
    for (const child of object.data) {
      if (child.type === 'tree') await visit(child.hash)
      else {
        expect(child.type).toBe('entry')
        expect(child.hash).toBe(child.data.hash)
        expect(child.name).toBe(child.data.files[0].filename)
        found.push(child.data)
      }
    }
  }
  await visit('root')
  expect(found).toEqual(entries)
  const missing = await request.get(`api/database/tree/${'0'.repeat(40)}.json`)
  expect(missing.status()).toBe(404)
  expect(missing.headers()['content-type']).toContain('application/json')
  expect((await missing.json()).error).toBeTruthy()
})

test('the browser synchronizes through tree objects without a paged fallback', async ({ page }) => {
  const trees = []
  const fallback = []
  const errors = []
  page.on('request', request => {
    if (request.url().includes('/api/database/tree/')) trees.push(request.url())
  })
  page.on('console', message => {
    if (message.text().includes('Use fallback') || message.text().includes('Use paged'))
      fallback.push(message.text())
    if (message.type() === 'error') errors.push(message.text())
  })
  page.on('pageerror', error => errors.push(String(error)))
  await page.goto('./')
  await expect.poll(() => trees.length).toBeGreaterThan(1)
  await expect(page.locator('img[src*="files/"]').first()).toBeVisible()
  expect(fallback).toEqual([])
  expect(errors).toEqual([])
})
