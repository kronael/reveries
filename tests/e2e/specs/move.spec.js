import { test, expect } from '@playwright/test'
import { signIn } from '../sign-in.js'

const baseURL = process.env.MOVE_REVERIES_URL
if (!baseURL) throw new Error('MOVE_REVERIES_URL is required for move.spec.js')

const phone = { baseURL, viewport: { width: 390, height: 844 }, isMobile: true, hasTouch: true }
const owner = { username: process.env.AUTH_REVERIES_USER, password: process.env.AUTH_REVERIES_PASSWORD }
const member = { username: process.env.AUTH_AGENT_USER, password: process.env.AUTH_AGENT_PASSWORD }

/**
 * The owner files one moment into a new folder from the phone, then trashes
 * one of its photos. The member sees the folder and never the trashed photo.
 */
test('an admin files a moment and trashes a photo', async ({ browser }) => {
  const admin = await browser.newContext(phone)
  const family = await browser.newContext(phone)
  await signIn(admin, baseURL, owner)
  await signIn(family, baseURL, member)
  const page = await admin.newPage()
  const photos = page.getByRole('button', { name: /^Open photo\b/ })
  const button = name => page.getByRole('button', { name, exact: true })
  const status = text => page.locator('.gallery-bar').getByRole('status').filter({ hasText: text })
  const total = async (context, query) => {
    const response = await context.request.get(`api/search.json?${new URLSearchParams({ q: query })}`)
    expect(response.status()).toBe(200)
    return (await response.json()).total
  }

  await page.goto('photos?q=')
  await expect(photos).toHaveCount(4)
  await button('Actions').tap()
  await button('Select photos').tap()
  await photos.nth(1).tap()
  await button('Select event').tap()
  await expect(status('3 selected')).toBeVisible()
  await button('Move or delete').tap()
  const panel = page.getByRole('complementary', { name: 'Move panel' })
  await expect(panel.getByRole('button', { name: 'Camera' })).toBeVisible()
  const folder = panel.getByRole('textbox', { name: 'New folder' })
  await expect(folder).toHaveValue('2026-05-18')
  await folder.fill('Prague')
  await panel.getByRole('button', { name: 'New folder' }).tap()
  await expect(status('3 photos moved to Prague')).toBeVisible()
  await expect.poll(() => total(family, 'path:Prague'), { timeout: 30000 }).toBe(3)

  await page.goto('photos?q=path:Prague')
  await expect(photos).toHaveCount(3)
  const trashed = await page.locator('[data-photo]').first().getAttribute('data-photo')
  expect(await total(family, `id:${trashed}`)).toBe(1)
  await button('Actions').tap()
  await button('Select photos').tap()
  await photos.first().tap()
  await button('Move or delete').tap()
  await panel.getByRole('button', { name: 'Trash' }).tap()
  await expect(status('1 photo moved to Trash')).toBeVisible()
  await expect(photos).toHaveCount(2, { timeout: 30000 })
  expect(await total(family, '')).toBe(3)
  expect(await total(family, 'path:"Trash"')).toBe(0)
  expect((await family.request.get(`api/entry/${trashed}`)).status()).toBe(404)

  const reader = await family.newPage()
  await reader.goto('photos?q=')
  await expect(reader.getByRole('button', { name: /^Open photo\b/ })).toHaveCount(3)
  await reader.getByRole('button', { name: 'Settings' }).tap()
  await expect(reader.getByRole('button', { name: 'Trash' })).toHaveCount(0)

  await page.goto('photos?q=')
  await button('Settings').tap()
  await button('Trash').tap()
  await expect(page.locator(`[data-photo="${trashed}"]`)).toBeVisible()
  await photos.first().tap()
  await expect(page.locator('.viewer img').first()).toHaveJSProperty('complete', true)
  await page.goBack()
  await button('Actions').tap()
  await button('Select photos').tap()
  await photos.first().tap()
  await button('Put back').tap()
  await expect(status('1 photo put back')).toBeVisible()
  await expect.poll(() => total(family, 'path:Prague'), { timeout: 30000 }).toBe(3)
  await expect.poll(() => total(admin, 'path:"Trash"'), { timeout: 30000 }).toBe(0)
  await admin.close()
  await family.close()
})
