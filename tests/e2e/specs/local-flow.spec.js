import { createHash } from 'node:crypto'
import { copyFileSync, readFileSync, unlinkSync } from 'node:fs'
import path from 'node:path'
import { test, expect, request as playwrightRequest } from '@playwright/test'

const env = name => {
  const value = process.env[name]
  if (!value) throw new Error(`required local environment ${name} is absent`)
  return value
}

const controlURL = env('LOCAL_CONTROL_URL')
const prefixURL = env('PREFIX_REVERIES_URL')
const authURL = env('AUTH_REVERIES_URL')
const staticRootURL = env('STATIC_ROOT_URL')
const staticNestedURL = env('STATIC_NESTED_URL')
const sourceDir = env('LOCAL_SOURCE_DIR')
const expected = JSON.parse(readFileSync(env('LOCAL_EXPECTED_FILE'), 'utf8'))
const initial = new Map(expected.initial.map(entry => [entry.filename, entry]))

const watchPage = page => {
  const problems = []
  let expectedTextFailure = false
  page.on('console', message => {
    const expectedFailure = message.text().includes('503 (Service Unavailable)') ||
      message.text().includes('deterministic inference failure')
    if (message.type() === 'error' && !expectedFailure) problems.push(`console: ${message.text()}`)
  })
  page.on('pageerror', error => problems.push(`page: ${error}`))
  page.on('requestfailed', request => {
    if (!request.url().endsWith('/api/events/stream')) {
      problems.push(`request: ${request.url()} ${request.failure()?.errorText}`)
    }
  })
  page.on('response', response => {
    const url = new URL(response.url())
    const api = url.pathname.includes('/api/') || url.pathname.endsWith('/text-embed')
    const contentType = response.headers()['content-type'] || ''
    if (api && contentType.includes('text/html')) {
      problems.push(`api html: ${response.url()}`)
    }
    if (response.status() >= 400) {
      const allowed = expectedTextFailure && response.status() === 503 &&
        url.pathname.endsWith('/text-embed')
      if (!allowed) problems.push(`response: ${response.status()} ${response.url()}`)
    }
  })
  return {
    problems,
    expectTextFailure(value) {
      expectedTextFailure = value
    },
  }
}

const assertClean = (...watches) => {
  expect(watches.flatMap(watch => watch.problems)).toEqual([])
}

const entries = async request => {
  const response = await request.get('api/database.json')
  expect(response.status()).toBe(200)
  expect(response.headers()['content-type']).toContain('application/json')
  return (await response.json()).data
}

const search = async (page, term, submit = 'enter') => {
  const input = page.getByRole('textbox', { name: 'Search media' })
  await expect(input).toBeVisible()
  await input.fill(term)
  if (submit === 'button') await page.getByRole('button', { name: 'Search' }).click()
  else await input.press('Enter')
}

const openDetails = async page => {
  const edit = page.getByRole('button', { name: 'Edit tags' })
  if (!(await edit.isVisible())) {
    await page.getByRole('button', { name: 'Show media details' }).click()
  }
  await expect(edit).toBeVisible()
}

const rpc = async (request, method, params) => {
  const response = await request.post('mcp', {
    headers: {
      Accept: 'application/json, text/event-stream',
      'MCP-Protocol-Version': '2025-11-25',
    },
    data: { jsonrpc: '2.0', id: 22, method, params },
  })
  expect(response.status()).toBe(200)
  const message = await response.json()
  expect(message.error).toBeUndefined()
  return message.result
}

const tool = (request, name, args) => rpc(request, 'tools/call', {
  name,
  arguments: args,
})

const importSources = async control => {
  const response = await control.post('import')
  const result = await response.json()
  expect(response.status(), result.output || result.error).toBe(200)
  expect(result.code).toBe(0)
  expect(result.signal).toBeNull()
  return result.output.trim()
}

test('fresh static exports preserve collection playback and deep links', async ({ browser }) => {
  for (const baseURL of [staticRootURL, staticNestedURL]) {
    const context = await browser.newContext({ baseURL })
    const page = await context.newPage()
    const watch = watchPage(page)
    const requests = []
    page.on('request', request => requests.push(request.url()))
    await page.goto('./')
    await expect(page.getByRole('button', { name: 'Open golden-retriever.jpg' })).toBeVisible()
    await page.getByRole('button', { name: 'Collections' }).click()
    await expect(page).toHaveURL(new URL('collections', baseURL).href)
    await expect(page.getByRole('heading', { name: 'Collections' })).toBeVisible()
    await expect(page.getByRole('button', { name: 'Create collection' })).toBeDisabled()
    await page.getByRole('link', { name: 'Exported highlights' }).click()
    await expect(page).toHaveURL(new URL('collections/exported-highlights', baseURL).href)
    await expect(page.getByRole('heading', { name: 'Exported highlights' })).toBeVisible()
    await expect(page.getByText('This gallery is read-only. Collection changes are disabled.'))
      .toBeVisible()
    await expect(page.getByRole('button', { name: 'Edit collection' })).toBeDisabled()
    await expect(page.getByRole('button', { name: 'Delete collection' })).toBeDisabled()
    const members = page.getByRole('list', { name: 'Collection members' })
      .getByRole('listitem')
    await expect(members).toHaveText([
      'fixture-video.webm',
      'Missing media',
      'golden-retriever.jpg',
    ])
    const player = page.getByRole('region', { name: 'Collection player' })
    await expect(player.getByRole('status')).toHaveText('1 of 2: fixture-video.webm')
    await player.getByRole('button', { name: 'Next' }).click()
    await expect(player.getByRole('status')).toHaveText('2 of 2: golden-retriever.jpg')
    await page.reload()
    await expect(page.getByRole('heading', { name: 'Exported highlights' })).toBeVisible()
    await expect(page.getByRole('region', { name: 'Collection player' }).getByRole('status'))
      .toHaveText('1 of 2: fixture-video.webm')
    await page.getByRole('link', { name: 'Open media' }).click()
    await expect(page).toHaveURL(new URL('view/b4527768d519', baseURL).href)
    await expect(page.locator('video[aria-label="fixture-video.webm"]')).toBeVisible()
    await page.goto('./')
    await page.getByRole('button', { name: 'Open golden-retriever.jpg' }).click()
    await expect(page).toHaveURL(new URL('view/1170e91d4691', baseURL).href)
    await page.reload()
    await expect(page.getByRole('img', { name: 'golden-retriever.jpg' })).toBeVisible()
    expect(requests.filter(url => /^https?:/.test(url) && !url.startsWith(baseURL))).toEqual([])
    assertClean(watch)
    await context.close()
  }
})

test('authenticated, prefixed, and mobile browsers expose the required search controls', async ({ browser }) => {
  const anonymous = await playwrightRequest.newContext({ baseURL: authURL })
  expect((await anonymous.get('api/database.json')).status()).toBe(401)
  await anonymous.dispose()

  const auth = await browser.newContext({
    baseURL: authURL,
    httpCredentials: {
      username: env('AUTH_REVERIES_USER'),
      password: env('AUTH_REVERIES_PASSWORD'),
      send: 'always',
    },
  })
  const authPage = await auth.newPage()
  const authWatch = watchPage(authPage)
  await authPage.goto('./')
  await expect(authPage.getByRole('button', { name: /^Open / })).toHaveCount(3)
  await expect(authPage.getByRole('textbox', { name: 'Search media' })).toBeVisible()
  assertClean(authWatch)
  await auth.close()

  const prefixed = await browser.newContext({
    baseURL: prefixURL,
    viewport: { width: 1365, height: 768 },
    permissions: ['clipboard-read', 'clipboard-write'],
  })
  const prefixPage = await prefixed.newPage()
  const prefixWatch = watchPage(prefixPage)
  const prefixRequests = []
  prefixPage.on('request', request => prefixRequests.push(request.url()))
  await prefixPage.goto('./')
  await search(prefixPage, 'filename:city-night.jpg')
  await expect(prefixPage.getByRole('button', { name: 'Open city-night.jpg' })).toBeVisible()
  await prefixPage.getByRole('button', { name: 'Open city-night.jpg' }).click()
  await prefixPage.getByRole('button', { name: 'Show media details' }).click()
  const selectedId = new URL(prefixPage.url()).pathname.split('/').at(-1)
  expect(selectedId).toMatch(/^[0-9a-f]{12}$/)
  const sharedURL = `${prefixURL}share/${selectedId}`
  const share = prefixPage.getByRole('link', { name: 'Share media' })
  await expect(share).toHaveAttribute('href', sharedURL)
  await share.click()
  await expect.poll(() => prefixPage.evaluate(() => navigator.clipboard.readText())).toBe(sharedURL)
  await prefixPage.evaluate(async baseURL => {
    await navigator.serviceWorker.register(new URL('sw.js', baseURL), {
      scope: new URL('.', baseURL).pathname,
    })
    await navigator.serviceWorker.ready
  }, prefixURL)
  await expect.poll(() => prefixPage.evaluate(() => !!navigator.serviceWorker.controller)).toBe(true)
  await prefixPage.goto(sharedURL)
  await prefixPage.reload()
  await expect(prefixPage.getByRole('img', { name: 'city-night.jpg' })).toBeVisible()
  expect(prefixRequests.filter(url => /^https?:/.test(url) && !url.startsWith(prefixURL))).toEqual([])
  assertClean(prefixWatch)
  await prefixed.close()

  const mobile = await browser.newContext({
    baseURL: prefixURL,
    viewport: { width: 390, height: 844 },
    isMobile: true,
    hasTouch: true,
  })
  const mobilePage = await mobile.newPage()
  const mobileWatch = watchPage(mobilePage)
  await mobilePage.goto('./')
  await mobilePage.getByRole('button', { name: 'Search' }).click()
  const mobileInput = mobilePage.getByRole('textbox', { name: 'Search media' })
  await expect(mobileInput).toBeFocused()
  await search(mobilePage, 'filename:golden-retriever.jpg', 'button')
  await expect(mobilePage.getByRole('button', { name: 'Open golden-retriever.jpg' })).toBeVisible()
  assertClean(mobileWatch)
  await mobile.close()
})

/** Source add, change, and removal update the mounted browser through the real server watcher. */
test('server source watching imports every change and reloads the open browser', async ({ browser }) => {
  const context = await browser.newContext({ baseURL: env('LOCAL_WATCH_URL') })
  const page = await context.newPage()
  const watch = watchPage(page)
  const source = env('LOCAL_WATCH_SOURCE_DIR')
  const stream = page.waitForResponse(response => response.url().endsWith('/api/events/stream'))
  await page.goto('./')
  expect((await stream).status()).toBe(200)
  await expect(page.getByRole('button', { name: /^Open / })).toHaveCount(1)
  await expect(page.getByRole('button', { name: 'Open golden-retriever.jpg' })).toBeVisible()

  copyFileSync(env('LOCAL_CITY_FIXTURE'), path.join(source, 'city-night.jpg'))
  const city = page.getByRole('img', { name: 'city-night.jpg' })
  await expect(city).toHaveAttribute(
    'src', new RegExp(initial.get('city-night.jpg').id.slice(4)),
    { timeout: 25_000 },
  )
  await expect(page.getByRole('button', { name: /^Open / })).toHaveCount(2)

  copyFileSync(env('LOCAL_MOUNTAIN_FIXTURE'), path.join(source, 'city-night.jpg'))
  await expect(city).toHaveAttribute(
    'src', new RegExp(expected.changed.id.slice(4)), { timeout: 25_000 },
  )

  unlinkSync(path.join(source, 'golden-retriever.jpg'))
  await expect(page.getByRole('button', { name: 'Open golden-retriever.jpg' }))
    .toHaveCount(0, { timeout: 25_000 })
  expect((await entries(context.request)).map(entry => entry.id)).toEqual([expected.changed.id])
  assertClean(watch)
  await context.close()
})

test('fresh import survives writes and restart, then reloads every incremental source change', async ({ browser, request, baseURL }) => {
  const imported = await entries(request)
  expect(imported.map(entry => ({
    filename: entry.files[0].filename,
    id: entry.id,
    type: entry.type,
  })).sort((left, right) => left.filename.localeCompare(right.filename))).toEqual(
    expected.initial.map(({ filename, id, type }) => ({ filename, id, type }))
      .toSorted((left, right) => left.filename.localeCompare(right.filename)),
  )
  for (const entry of imported) {
    expect(entry.semanticEmbedding).toMatchObject({
      model: expected.model,
      version: expected.version,
      revision: expected.revision,
      dimensions: expected.dimensions,
    })
    expect(entry.semanticEmbedding.data).toHaveLength(expected.dimensions)
  }

  const context = await browser.newContext({ baseURL })
  const page = await context.newPage()
  const second = await context.newPage()
  const pageWatch = watchPage(page)
  const secondWatch = watchPage(second)
  await Promise.all([page.goto('./'), second.goto('./')])
  await expect(page.getByRole('button', { name: /^Open / })).toHaveCount(3)

  const dogButton = page.getByRole('button', { name: 'Open golden-retriever.jpg' })
  await dogButton.focus()
  await expect(dogButton).toBeFocused()
  await dogButton.press('Enter')
  await expect(page).toHaveURL(new RegExp(`/view/${initial.get('golden-retriever.jpg').shortId}$`))
  await expect(page.getByRole('img', { name: 'golden-retriever.jpg' })).toBeVisible()
  await openDetails(page)
  const download = page.getByTitle('Download original file golden-retriever.jpg')
  const downloadURL = await download.getAttribute('href')
  expect(downloadURL).toContain('sources/source/golden-retriever.jpg')
  const source = await request.get(downloadURL)
  expect.soft(source.status(), `browser download URL ${downloadURL}`).toBe(200)
  const canonicalSource = await request.get('api/sources/source/golden-retriever.jpg')
  expect(canonicalSource.status()).toBe(200)
  expect(createHash('sha1').update(await canonicalSource.body()).digest('hex')).toBe(
    initial.get('golden-retriever.jpg').id,
  )
  const shareURL = await page.getByRole('link', { name: 'Share media' }).getAttribute('href')
  const shared = await context.newPage()
  const sharedWatch = watchPage(shared)
  await shared.goto(shareURL)
  await shared.reload()
  await expect(shared.getByRole('img', { name: 'golden-retriever.jpg' })).toBeVisible()
  assertClean(sharedWatch)
  await shared.close()

  await page.goto(`view/${initial.get('fixture-video.webm').id}`)
  const video = page.locator('video[aria-label="fixture-video.webm"]')
  await expect(video).toBeVisible()
  const videoSource = video.locator('source')
  await expect(videoSource).toHaveAttribute('src', /video-preview-720\.mp4$/)
  await openDetails(page)
  await expect(page.getByTitle('Download original file fixture-video.webm')).toBeVisible()
  await expect(page.getByText('00:01, 320x180', { exact: true })).toBeVisible()
  await expect(page.getByText(/NaN/)).toHaveCount(0)

  await page.goto('./')
  await search(page, 'filename:golden-retriever.jpg')
  await expect(page.getByRole('button', { name: 'Open golden-retriever.jpg' })).toBeVisible()
  await expect(page.getByRole('button', { name: /^Open / })).toHaveCount(1)
  await page.goto('./')
  const embedded = page.waitForResponse(response =>
    response.request().method() === 'POST' && response.url().endsWith('/text-embed'))
  await search(page, 'dog', 'button')
  const embeddingResponse = await embedded
  expect(embeddingResponse.status()).toBe(200)
  expect(await embeddingResponse.json()).toEqual({
    model: expected.model,
    version: expected.version,
    revision: expected.revision,
    data: [1, 0, 0, 0],
  })
  await expect(page.getByRole('button', { name: 'Open golden-retriever.jpg' })).toBeVisible()

  pageWatch.expectTextFailure(true)
  await search(page, 'broken', 'button')
  await expect(page.getByRole('alert')).toContainText('deterministic inference failure')
  pageWatch.expectTextFailure(false)
  await search(page, 'dog', 'button')
  await expect(page.getByRole('alert')).toHaveCount(0)
  await expect(page.getByRole('button', { name: 'Open golden-retriever.jpg' })).toBeVisible()

  const stream = second.waitForResponse(response => response.url().endsWith('/api/events/stream'))
  await Promise.all([
    page.goto(`view/${initial.get('golden-retriever.jpg').id}`),
    second.goto(`view/${initial.get('golden-retriever.jpg').id}`),
  ])
  expect((await stream).status()).toBe(200)
  await Promise.all([openDetails(page), openDetails(second)])
  await page.getByRole('button', { name: 'Edit tags' }).click()
  await page.getByRole('textbox', { name: 'Tags' }).fill('s22-shared')
  await page.getByRole('button', { name: 'Save Tags' }).click()
  await expect(second.getByRole('button', { name: 's22-shared', exact: true })).toBeVisible()

  await rpc(request, 'initialize', {
    protocolVersion: '2025-11-25',
    capabilities: {},
    clientInfo: { name: 's22', version: '1' },
  })
  const mcpTag = await tool(request, 'tag', {
    entry_ids: [initial.get('golden-retriever.jpg').id],
    tag: 's22-mcp',
    action: 'add',
  })
  expect(mcpTag.isError).not.toBe(true)
  await expect(second.getByRole('button', { name: 's22-mcp', exact: true })).toBeVisible()
  const mcpCollection = await tool(request, 'put_collection', {
    id: 's22-mcp-collection',
    name: 'S22 MCP collection',
    kind: 'album',
    entry_ids: [
      initial.get('golden-retriever.jpg').id,
      initial.get('fixture-video.webm').id,
    ],
  })
  expect(mcpCollection.isError).not.toBe(true)
  await second.goto('collections')
  await expect(second.getByRole('link', { name: 'S22 MCP collection' })).toBeVisible()

  await page.goto('collections/new')
  await page.getByRole('textbox', { name: 'Name', exact: true }).fill('S22 UI collection')
  await page.getByRole('combobox', { name: 'Kind', exact: true }).selectOption('slideshow')
  await page.getByRole('checkbox', { name: 'golden-retriever.jpg', exact: true }).check()
  await page.getByRole('checkbox', { name: 'fixture-video.webm', exact: true }).check()
  await page.getByRole('button', { name: 'Move item 2 up' }).click()
  await page.getByRole('button', { name: 'Save collection' }).click()
  await expect(page.getByRole('region', { name: 'Collection player' }).getByRole('status'))
    .toHaveText('1 of 2: fixture-video.webm')
  await page.getByRole('button', { name: 'Edit collection' }).click()
  await page.getByRole('textbox', { name: 'Name', exact: true }).fill('S22 UI collection edited')
  await page.getByRole('button', { name: 'Save collection' }).click()
  await expect(page.getByRole('heading', { name: 'S22 UI collection edited' })).toBeVisible()
  await page.getByRole('button', { name: 'Delete collection' }).click()
  await expect(page.getByRole('link', { name: 'S22 UI collection edited' })).toHaveCount(0)

  await context.close()

  const control = await playwrightRequest.newContext({ baseURL: controlURL })
  const before = await (await control.get('health')).json()
  const restarted = await control.post('restart')
  expect(restarted.status()).toBe(200)
  const restart = await restarted.json()
  expect(restart.previous).toBe(before.pid)
  expect(restart.pid).not.toBe(before.pid)

  const restoredContext = await browser.newContext({ baseURL: prefixURL, viewport: { width: 1365, height: 768 } })
  const restored = await restoredContext.newPage()
  const restoredWatch = watchPage(restored)
  await restored.goto(`view/${initial.get('golden-retriever.jpg').id}`)
  await openDetails(restored)
  await expect(restored.getByRole('button', { name: 's22-shared', exact: true })).toBeVisible()
  await expect(restored.getByRole('button', { name: 's22-mcp', exact: true })).toBeVisible()
  await restored.goto('collections')
  await expect(restored.getByRole('link', { name: 'S22 MCP collection' })).toBeVisible()

  await restored.goto('./')
  copyFileSync(env('LOCAL_BEACH_FIXTURE'), path.join(sourceDir, expected.added.filename))
  expect(await importSources(control)).toBe('imported 1 files, extracted 1, database 4 entries')
  await expect(restored.getByRole('button', { name: 'Open beach-sunset.jpg' })).toBeVisible()

  const cityImage = restored.getByRole('img', { name: 'city-night.jpg' })
  await expect(cityImage).toHaveAttribute('src', new RegExp(initial.get('city-night.jpg').id.slice(4)))
  copyFileSync(env('LOCAL_MOUNTAIN_FIXTURE'), path.join(sourceDir, expected.changed.filename))
  expect(await importSources(control)).toBe('imported 1 files, extracted 1, database 4 entries')
  await expect(cityImage).toHaveAttribute('src', new RegExp(expected.changed.id.slice(4)))

  unlinkSync(path.join(sourceDir, 'golden-retriever.jpg'))
  expect(await importSources(control)).toBe('imported 1 files, extracted 0, database 3 entries')
  await expect(restored.getByRole('button', { name: 'Open golden-retriever.jpg' })).toHaveCount(0)
  const final = await entries(request)
  expect(final.map(entry => entry.id).sort()).toEqual([
    initial.get('fixture-video.webm').id,
    expected.added.id,
    expected.changed.id,
  ].sort())
  assertClean(pageWatch, secondWatch, restoredWatch)
  await restoredContext.close()
  await control.dispose()
})
