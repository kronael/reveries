import { test, expect } from '@playwright/test'

/**
 * The server renders window.__homeGallery into the index page on every
 * request, so a copy the service worker cached at install is stale.
 */

test.fixme('RV129: a second navigation to the index page is not served by the service worker', async ({ page, baseURL }) => {
  await page.goto('./')
  await page.evaluate(async baseURL => {
    await navigator.serviceWorker.register(new URL('sw.js', baseURL), {
      scope: new URL('.', baseURL).pathname,
    })
    await navigator.serviceWorker.ready
  }, baseURL)
  await expect.poll(() => page.evaluate(() => !!navigator.serviceWorker.controller)).toBe(true)

  const response = await page.goto('./')
  expect(response.fromServiceWorker(), 'index page answered by the service worker').toBe(false)
})
