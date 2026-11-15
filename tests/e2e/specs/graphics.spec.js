import { test, expect } from '@playwright/test'

const views = {
  phone: { viewport: { width: 390, height: 844 }, isMobile: true, hasTouch: true },
  desktop: { viewport: { width: 1440, height: 900 } },
}

const overlay = 'canvas[aria-hidden]'

const animationsOn = page => page.addInitScript(() =>
  localStorage.setItem('gallery-single-view', JSON.stringify({ state: { reduceMotion: false } })))

const readyCard = async page => {
  await page.goto('browse/albums')
  const card = page.locator('.group-card').filter({ has: page.locator('img[data-id]') }).first()
  await expect(card).toBeVisible()
  await expect.poll(() => card.locator('img').evaluateAll(images =>
    images.filter(image => image.complete && image.naturalWidth > 0).length)).toBeGreaterThan(0)
  return card
}

const frame = async (page, testInfo, name) => {
  await page.waitForSelector(overlay, { state: 'attached', timeout: 2000 })
  await page.screenshot({ path: testInfo.outputPath(`${name}.png`) })
  await page.waitForSelector(overlay, { state: 'detached', timeout: 2000 })
}

const press = (locator, device) => (device.hasTouch ? locator.tap() : locator.click())

test.describe('photo transitions', () => {
  for (const [view, device] of Object.entries(views)) {
    test.describe(view, () => {
      test.use(device)

      test('a mosaic unpacks and a photo opens and closes with the overlay', async ({ page }, testInfo) => {
        await animationsOn(page)
        const card = await readyCard(page)
        await Promise.all([frame(page, testInfo, `${view}-unpack`), press(card, device)])
        await expect(page).toHaveURL(/photos\?q=/)
        const tile = page.locator('[data-photo]:not(:has(.video-badge)) > button').first()
        await expect.poll(() => tile.locator('img').evaluate(image => image.complete && image.naturalWidth > 0)).toBe(true)
        await Promise.all([frame(page, testInfo, `${view}-open`), press(tile, device)])
        await expect(page).toHaveURL(/view\//)
        await page.waitForTimeout(300)
        await Promise.all([frame(page, testInfo, `${view}-close`), page.keyboard.press('Escape')])
        await expect(page).toHaveURL(/photos\?q=/)
        await expect(page.locator(overlay)).toHaveCount(0)
        await expect(tile.locator('img')).toHaveCSS('visibility', 'visible')
      })

      const noOverlay = async (page, device) => {
        const card = await readyCard(page)
        const appeared = page.waitForSelector(overlay, { state: 'attached', timeout: 600 }).then(() => true, () => false)
        await press(card, device)
        await expect(page).toHaveURL(/photos\?q=/)
        await expect(page.locator('[data-photo]').first()).toBeVisible()
        expect(await appeared).toBe(false)
      }

      test('reduced motion shows the photos without the overlay', async ({ page }) => {
        await animationsOn(page)
        await page.emulateMedia({ reducedMotion: 'reduce' })
        await noOverlay(page, device)
      })

      test('a browser without WebGL shows the photos without the overlay', async ({ page }) => {
        await animationsOn(page)
        await page.addInitScript(() => {
          const getContext = HTMLCanvasElement.prototype.getContext
          HTMLCanvasElement.prototype.getContext = function (type, ...rest) {
            return type === 'webgl' ? null : getContext.call(this, type, ...rest)
          }
        })
        await noOverlay(page, device)
      })
    })
  }
})
