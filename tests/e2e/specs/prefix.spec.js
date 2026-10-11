import { test, expect } from '@playwright/test'

/**
 * The gallery behind a proxy that strips a path prefix, as it is served at
 * https://krons.cx/reveries/. A root-absolute URL anywhere would leave the
 * prefix and answer from the wrong place, so every request the page makes is
 * recorded and checked.
 *
 * PREFIX_REVERIES_URL is the prefixed address, for example
 * http://127.0.0.1:8080/reveries/. `make e2e-local` starts the proxy; against
 * a deployed instance set it to the public address. Without it the specs skip.
 */

const url = process.env.PREFIX_REVERIES_URL
const baseURL = url && (url.endsWith('/') ? url : `${url}/`)

test.describe('a gallery served below a path prefix', () => {
  test.skip(!url, 'PREFIX_REVERIES_URL is not set')
  test.use({ baseURL })

  // A gallery without events answers api/events.json with 404 by design, so
  // that one 404 is not a lost prefix.
  const record = page => {
    const seen = { requests: [], missing: [] }
    page.on('request', request => {
      if (/^https?:/.test(request.url())) seen.requests.push(request.url())
    })
    page.on('response', response => {
      if (response.status() === 404 && response.url() !== `${baseURL}api/events.json`) {
        seen.missing.push(response.url())
      }
    })
    return seen
  }

  const firstPhoto = page => page.locator('img[src*="files/"]').first()

  test('every request of the front page stays under the prefix', async ({ page }) => {
    const seen = record(page)
    await page.goto('./')
    await expect(firstPhoto(page)).toBeVisible({ timeout: 20000 })

    expect(seen.requests.length, 'requests made').toBeGreaterThan(3)
    expect(seen.requests.filter(request => !request.startsWith(baseURL))).toEqual([])
    expect(seen.missing).toEqual([])

    expect(await page.evaluate(() => window.__homeGallery)).toBeTruthy()
    expect(await page.evaluate(() => document.baseURI)).toBe(baseURL)
    expect(await page.locator('base').getAttribute('href')).toBe('./')
  })

  test('a photo opens under the prefix and its link survives a reload', async ({ page }) => {
    const seen = record(page)
    await page.goto('./')
    await firstPhoto(page).click()
    await expect(page).toHaveURL(new RegExp(`^${baseURL}view/[0-9a-f]+`), { timeout: 15000 })
    const link = page.url()

    await page.reload()
    await expect(firstPhoto(page)).toBeVisible({ timeout: 20000 })
    expect(page.url()).toBe(link)
    expect(await page.locator('base').getAttribute('href')).toBe('../')
    expect(await page.evaluate(() => document.baseURI)).toBe(baseURL)
    expect(await firstPhoto(page).evaluate(img => img.naturalWidth > 0)).toBe(true)

    expect(seen.requests.filter(request => !request.startsWith(baseURL))).toEqual([])
    expect(seen.missing).toEqual([])
  })

  test('the API, the files and the manifest answer under the prefix', async ({ request }) => {
    const database = await request.get('api/database.json')
    expect(database.status()).toBe(200)
    const preview = (await database.json()).data[0].previews[0]
    expect((await request.get(`files/${preview}`)).status()).toBe(200)

    const manifestUrl = new URL('manifest.webmanifest', baseURL)
    const manifest = await request.get(manifestUrl.href)
    expect(manifest.status()).toBe(200)
    const { icons, scope, start_url: start } = await manifest.json()
    for (const reference of [scope, start, ...icons.map(icon => icon.src)]) {
      const resolved = new URL(reference, manifestUrl)
      expect(resolved.href.startsWith(baseURL), reference).toBe(true)
    }
    for (const icon of icons) {
      const response = await request.get(new URL(icon.src, manifestUrl).href)
      expect(response.status(), icon.src).toBe(200)
    }
  })

  test('the event stream opens under the prefix', async ({ page }) => {
    await page.goto('./')
    const first = await page.evaluate(async () => {
      const controller = new AbortController()
      const response = await fetch('api/events/stream', { signal: controller.signal })
      const { value } = await response.body.getReader().read()
      controller.abort()
      return { status: response.status, url: response.url, text: new TextDecoder().decode(value) }
    })

    expect(first.status).toBe(200)
    expect(first.url).toBe(`${baseURL}api/events/stream`)
    expect(first.text).toContain('event: hello')
  })

  test('text-embed is routed through the prefix', async ({ request }) => {
    const response = await request.post('text-embed', { data: { text: 'dog' } })

    // The route, not the inference service, is under test: the proxy answers
    // 404 for a path outside the prefix, so any answer from the gallery shows
    // the request stayed inside it.
    expect(response.url()).toBe(`${baseURL}text-embed`)
    expect(response.status()).not.toBe(404)
  })
})
