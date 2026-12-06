import { test, expect } from '@playwright/test'

/**
 * The browser application as a person meets it: the page loads, photos appear,
 * and opening one shows it.
 */

test('the index page carries the state the first render needs', async ({ page }) => {
  await page.goto('./')

  const state = await page.evaluate(() => window.__homeGallery)
  expect(state, 'injected state').toBeTruthy()
  expect(state.title, 'title').toBeTruthy()
  expect(Array.isArray(state.searchPage.items), 'entries').toBe(true)
  expect(Array.isArray(state.disabled), 'disabled').toBe(true)
  expect(state.searchQuery, 'searchQuery').toBe('')
  expect(state.searchPage.limit).toBe(200)
  expect(state.searchPage.items.length).toBeLessThanOrEqual(200)

  // The state must be real entries, not a placeholder, or the first screen is
  // empty until the database arrives.
  if (state.searchPage.items.length) {
    expect(state.searchPage.items[0].id).toMatch(/^[0-9a-f]{40}$/)
    expect(state.searchPage.items[0].files).toBeUndefined()
    expect(state.searchPage.items[0].semanticEmbedding).toBeUndefined()
  }
})

test('the page is not cached, so a redeployed webapp is picked up', async ({ request }) => {
  const response = await request.get('./')
  expect(response.headers()['cache-control']).toContain('no-cache')
  expect(response.headers()['content-type']).toContain('text/html')
})

test('photos are rendered on the front page', async ({ page }) => {
  const failed = []
  page.on('response', response => {
    if (response.url().includes('/files/') && response.status() >= 400) {
      failed.push(`${response.status()} ${response.url()}`)
    }
  })

  await page.goto('./')
  const images = page.locator('img[src*="files/"]')
  await expect(images.first()).toBeVisible({ timeout: 20000 })

  const count = await images.count()
  expect(count, 'rendered photos').toBeGreaterThan(0)
  expect(failed, 'failed image requests').toEqual([])

  // A rendered image must have actually decoded, not just have a src.
  const decoded = await images.first().evaluate(img => img.naturalWidth > 0)
  expect(decoded, 'first photo decoded').toBe(true)
})

test('the application reports no console errors on load', async ({ page }) => {
  const errors = []
  page.on('console', message => {
    if (message.type() === 'error') errors.push(message.text())
  })
  page.on('pageerror', error => errors.push(String(error)))

  await page.goto('./')
  await page.locator('img[src*="files/"]').first().waitFor({ timeout: 20000 })
  expect(errors).toEqual([])
})

test('the page runs under its Content-Security-Policy', async ({ page }) => {
  await page.addInitScript(() => {
    window.__violations = []
    document.addEventListener('securitypolicyviolation', event => {
      window.__violations.push(`${event.violatedDirective} ${event.blockedURI}`)
    })
  })
  const noViolations = async () => expect(await page.evaluate(() => window.__violations)).toEqual([])
  const response = await page.goto('./')
  expect(response.headers()['content-security-policy']).toContain("script-src 'self'")

  const first = page.locator('img[src*="files/"]').first()
  await first.waitFor({ timeout: 20000 })
  await noViolations()
  await first.click()
  await expect(page).toHaveURL(/\/view\/|\/similar\/|\/share\//, { timeout: 15000 })
  await noViolations()

  await page.goto('map')
  await expect(page.locator('.leaflet-container')).toBeVisible({ timeout: 20000 })
  await noViolations()
  await page.goto('play?q=')
  await expect(page.locator('main.slideshow img').first()).toBeVisible({ timeout: 20000 })
  await noViolations()
})

test('opening a photo shows a larger view of it', async ({ page }) => {
  await page.goto('./')
  const first = page.locator('img[src*="files/"]').first()
  await first.waitFor({ timeout: 20000 })
  await first.click()

  // The single view addresses one entry, so the url names it.
  await expect(page).toHaveURL(/\/view\/|\/similar\/|\/share\//, { timeout: 15000 })
  const shown = page.locator('img[src*="files/"]').first()
  await expect(shown).toBeVisible()
  expect(await shown.evaluate(img => img.naturalWidth > 0)).toBe(true)
})

test('the search box accepts a query and navigates', async ({ page }) => {
  await page.goto('./')
  const search = page.getByRole('textbox', { name: 'Search photos, tags, places' })

  await search.fill('beach')
  await search.press('Enter')
  await expect(page).toHaveURL(/search/i, { timeout: 15000 })
})

test('an unknown route still serves the application', async ({ page }) => {
  // The browser owns routing, so an unknown path is the app, not a 404 page.
  const response = await page.goto('years')
  expect(response.status()).toBe(200)
  expect(await page.evaluate(() => window.__homeGallery)).toBeTruthy()
})

test('a keyboard alone opens all photos, plays them, steps and leaves', async ({ page }) => {
  await page.goto('./')
  await expect(page.locator('[data-focus="category:all"]')).toBeVisible()
  for (let tab = 0; tab < 20 && !await page.evaluate(() =>
    document.activeElement?.matches('[data-focus="category:all"]')); tab++) await page.keyboard.press('Tab')
  await page.keyboard.press('Enter')
  await expect(page).toHaveURL(/\/photos\?q=$/)
  await page.keyboard.press('p')
  await expect(page).toHaveURL(/\/play\?q=$/)
  const slide = page.locator('main.slideshow img').first()
  await expect(slide).toBeVisible()
  const first = await slide.getAttribute('alt')
  await page.keyboard.press('ArrowRight')
  await expect(slide).not.toHaveAttribute('alt', first)
  await page.keyboard.press('ArrowLeft')
  await expect(slide).toHaveAttribute('alt', first)
  await page.keyboard.press('?')
  await expect(page.getByRole('complementary', { name: 'Shortcuts panel' })).toBeVisible()
  await page.keyboard.press('Escape')
  await expect(page.getByRole('complementary', { name: 'Shortcuts panel' })).toHaveCount(0)
  await page.keyboard.press('Escape')
  await expect(page).toHaveURL(/\/photos\?q=$/)
})
