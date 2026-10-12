import { test, expect } from '@playwright/test'

/** A deployed gallery keeps searchable media and shared pages inside its public prefix. */
test('the deployed gallery serves searchable media through its configured path', async ({ page, request, baseURL }) => {
  if (process.env.EXPECT_ML !== '1') throw new Error('smoke requires EXPECT_ML=1')
  const problems = []
  const requests = []
  page.on('console', message => {
    if (message.type() === 'error') problems.push(`console: ${message.text()}`)
  })
  page.on('pageerror', error => problems.push(`page: ${error}`))
  page.on('requestfailed', failed => {
    if (!failed.url().endsWith('/api/events/stream')) {
      problems.push(`request: ${failed.url()} ${failed.failure()?.errorText}`)
    }
  })
  page.on('request', sent => requests.push(sent.url()))
  page.on('response', response => {
    const url = new URL(response.url())
    const api = url.pathname.includes('/api/') || url.pathname.endsWith('/text-embed')
    if (api && (response.headers()['content-type'] || '').includes('text/html')) {
      problems.push(`api html: ${response.url()}`)
    }
    if (response.status() >= 400) problems.push(`response: ${response.status()} ${response.url()}`)
  })

  const databaseResponse = await request.get('api/database.json')
  expect(databaseResponse.status()).toBe(200)
  expect(databaseResponse.headers()['content-type']).toContain('application/json')
  const database = await databaseResponse.json()
  expect(database.data.length).toBeGreaterThan(0)
  const embedded = database.data.filter(entry => entry.semanticEmbedding)
  expect(embedded.length).toBeGreaterThan(0)
  for (const entry of embedded) {
    expect(entry.semanticEmbedding.model).toBe('siglip')
    expect(entry.semanticEmbedding.version).toBe(
      'google/siglip-base-patch16-256@b078df89e446d623010d890864d4207fe6399f61',
    )
    expect(entry.semanticEmbedding.dimensions).toBe(768)
    expect(entry.semanticEmbedding.data).toHaveLength(entry.semanticEmbedding.dimensions)
  }

  await page.goto('./')
  await expect(page.getByRole('button', { name: /^Open / }).first()).toBeVisible()
  const input = page.getByRole('textbox', { name: 'Search media' })
  await expect(input).toBeVisible()
  await input.fill('dog')
  const embeddedResponse = page.waitForResponse(response => response.url().endsWith('/text-embed'))
  await page.getByRole('button', { name: 'Search' }).click()
  expect((await embeddedResponse).status()).toBe(200)
  await expect(page.getByRole('button', { name: /^Open / }).first()).toBeVisible()
  await page.getByRole('button', { name: /^Open / }).first().click()
  await expect(page).toHaveURL(/\/view\//)
  await page.getByRole('button', { name: 'Show media details' }).click()
  const share = page.getByRole('link', { name: 'Share media' })
  const href = await share.getAttribute('href')
  await page.goto(href)
  await page.reload()
  await expect(page.locator('img[src*="files/"]').first()).toBeVisible()
  const origin = new URL(baseURL).origin
  const escaped = requests.filter(url => {
    const requested = new URL(url)
    if (requested.protocol === 'blob:') return requested.origin !== origin
    return !url.startsWith(baseURL)
  })
  expect(escaped).toEqual([])
  expect(problems).toEqual([])
})
