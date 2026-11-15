import { test, expect } from '@playwright/test'

const overlay = 'canvas[aria-hidden]'

test.describe('slideshow effects', () => {
  test.beforeEach(async ({ page }) => {
    await page.addInitScript(() =>
      localStorage.setItem('gallery-single-view', JSON.stringify({ state: { reduceMotion: false } })))
  })

  test('every slideshow page carries plans and Next keeps at most two photos', async ({ page }) => {
    const response = page.waitForResponse(answer => answer.url().includes('/api/search.json') &&
      answer.url().includes('slideshow=1'))
    await page.goto('play?q=')
    const bootstrap = await page.evaluate(() => window.__homeGallery?.searchPage)
    const body = bootstrap?.slideshow ? bootstrap : await (await response).json()
    expect(body.slideshow).toBe(true)
    const ids = body.items.map(item => item.id)
    for (const [index, item] of body.items.entries()) {
      expect(item.transition.from).toBe(ids[(index + ids.length - 1) % ids.length])
      expect(['fade', 'wipe', 'zoom']).toContain(item.transition.id)
      expect(item.transition.ms).toBeLessThanOrEqual(600)
    }
    const main = page.getByRole('main', { name: 'Slideshow' })
    await page.getByRole('button', { name: 'Pause' }).click()
    for (let step = 0; step < ids.length + 1; step++) {
      await page.getByRole('button', { name: 'Next' }).click()
      expect(await main.locator('img').count()).toBeLessThanOrEqual(2)
    }
    await expect(main.locator('img')).toHaveCount(1)
    await expect(page.locator(overlay)).toHaveCount(0)
  })

  test('browse, viewer and slideshow alternate and a lost context leaves playback working', async ({ page }) => {
    for (let round = 0; round < 3; round++) {
      await page.goto('browse/albums')
      const card = page.locator('.group-card').filter({ has: page.locator('img[data-id]') }).first()
      await card.click()
      await expect(page).toHaveURL(/photos\?q=/)
      await page.locator('[data-photo] > button').first().click()
      await expect(page).toHaveURL(/view\//)
      await page.keyboard.press('Escape')
      await page.goto('play?q=')
      await page.getByRole('button', { name: 'Next' }).click()
    }
    const lost = page.waitForSelector(overlay, { state: 'attached', timeout: 3000 }).then(() =>
      page.evaluate(() => document.querySelector('canvas[aria-hidden]')?.getContext('webgl')
        ?.getExtension('WEBGL_lose_context')?.loseContext()), () => null)
    for (let step = 0; step < 3; step++) await page.getByRole('button', { name: 'Next' }).click()
    await lost
    await page.getByRole('button', { name: 'Next' }).click()
    const main = page.getByRole('main', { name: 'Slideshow' })
    await expect(main.locator('img')).toHaveCount(1)
    await expect(main.locator('img')).toHaveCSS('visibility', 'visible')
    await expect(page.locator(overlay)).toHaveCount(0)
  })
})
