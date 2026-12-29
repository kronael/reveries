import { signIn } from '../sign-in.js'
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
const sourceDir = env('LOCAL_SOURCE_DIR')
const expected = JSON.parse(readFileSync(env('LOCAL_EXPECTED_FILE'), 'utf8'))
const initial = new Map(expected.initial.map(entry => [entry.filename, entry]))

const watchPage = page => {
  const problems = []
  page.on('console', message => {
    if (message.type() === 'error') problems.push(`console: ${message.text()}`)
  })
  page.on('pageerror', error => problems.push(`page: ${error}`))
  page.on('requestfailed', request => {
    if (!request.url().endsWith('/api/events/stream') && request.failure()?.errorText !== 'net::ERR_ABORTED') {
      problems.push(`request: ${request.url()} ${request.failure()?.errorText}`)
    }
  })
  page.on('response', response => {
    const url = new URL(response.url())
    const api = url.pathname.includes('/api/')
    const contentType = response.headers()['content-type'] || ''
    if (api && contentType.includes('text/html')) {
      problems.push(`api html: ${response.url()}`)
    }
    if (response.status() >= 400) problems.push(`response: ${response.status()} ${response.url()}`)
  })
  return {problems}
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
  let input = page.getByRole('textbox', { name: 'Search photos, tags, places' })
  if (!(await input.isVisible())) {
    if (!(await page.getByRole('button', {name: 'Search', exact: true}).isVisible()))
      await page.getByRole('button', {name: 'Photos', exact: true}).click()
    await page.getByRole('button', { name: 'Search', exact: true }).click()
    input = page.getByRole('textbox', { name: 'Search photos, tags, places' })
  }
  await expect(input).toBeVisible()
  await input.fill(term)
  if (submit === 'button') await input.locator('..').getByRole('button', { name: /^Search/ }).click()
  else await input.press('Enter')
}

const menuAction = async (page, name) => {
  if (name === 'Select photos' && await page.getByRole('button', {name, exact: true}).isVisible()) {
    await page.getByRole('button', {name, exact: true}).click()
    return
  }
  if (!(await page.getByRole('button', {name: 'Actions', exact: true}).isVisible()) && name === 'Select photos')
    await page.getByRole('button', {name: 'Photos', exact: true}).click()
  const actions = page.getByRole('button', {name: 'Actions', exact: true})
  if (await actions.isVisible()) await actions.click()
  await page.getByRole('button', {name, exact: true}).click()
}

const openDetails = async page => {
  const viewer = page.locator('.viewer')
  if ((await viewer.getAttribute('data-details')) === null) {
    await page.getByRole('button', {name: /^Details/}).click()
  }
  await expect(viewer).toHaveAttribute('data-details')
}

const photoById = (page, id) => page.locator(`[data-photo="${id}"] > button[aria-label^="Open "]`)
const photo = (page, filename) => photoById(page, initial.get(filename)?.id || expected.added.id)

const localContext = async (browser, options) => {
  const context = await browser.newContext(options)
  await context.route('**/*', route => {
    const url = new URL(route.request().url())
    if (url.hostname === '127.0.0.1' || url.hostname === 'localhost') return route.continue()
    return route.abort()
  })
  return context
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

/** The list, the viewer, the map and the slideshow run without a policy violation. */
test('the page runs under its Content-Security-Policy', async ({ browser, baseURL }) => {
  const context = await localContext(browser, { baseURL })
  const page = await context.newPage()
  await page.addInitScript(() => {
    window.__violations = []
    document.addEventListener('securitypolicyviolation', event => {
      window.__violations.push(`${event.violatedDirective} ${event.blockedURI}`)
    })
  })
  const noViolations = async () => expect(await page.evaluate(() => window.__violations)).toEqual([])
  const response = await page.goto('./photos?q=')
  expect(response.headers()['content-security-policy']).toContain("script-src 'self'")

  await expect(photo(page, 'city-night.jpg')).toBeVisible()
  await noViolations()
  await photo(page, 'city-night.jpg').click()
  await expect(page).toHaveURL(/\/view\//)
  await noViolations()

  await page.goto('map')
  await expect(page.locator('.leaflet-container')).toBeVisible({ timeout: 20000 })
  await noViolations()
  await page.goto('play?q=')
  await expect(page.locator('main.slideshow img').first()).toBeVisible({ timeout: 20000 })
  await noViolations()
  await context.close()
})

/** Native browse covers and trusted touch gestures work at desktop and narrow phone sizes. */
test('plain browse rails and native media gestures use real previews', async ({browser}) => {
  const context = await localContext(browser, {baseURL: prefixURL, hasTouch: true})
  const page = await context.newPage()
  const watch = watchPage(page)
  const client = await context.newCDPSession(page)
  const touch = (type, points) => client.send('Input.dispatchTouchEvent', {type, touchPoints: points})
  for (const width of [1440, 390, 320]) {
    await page.setViewportSize({width, height: width === 1440 ? 900 : 844})
    await page.goto('browse/years')
    await expect(page.locator('.year-section h2').first()).toBeVisible()
    await page.screenshot({path: `/tmp/reveries-v1-home-${width}.png`})
    const card = page.locator('.group-card').first()
    await expect(card.locator('img').first()).toBeVisible()
    await expect.poll(() => card.locator('img').first().evaluate(image => image.naturalWidth)).toBeGreaterThan(0)
    expect(await page.evaluate(() => document.documentElement.scrollWidth)).toBeLessThanOrEqual(width)
    await page.screenshot({path: `/tmp/reveries-v1-rail-real-${width}.png`})
    await card.click()
    await expect(page).toHaveURL(/\/photos\?q=/)
    await expect(page.getByRole('button', {name: /^Open /}).first()).toBeVisible()
  }
  await page.setViewportSize({width: 390, height: 844})
  await page.goto(`view/${initial.get('golden-retriever.jpg').id}`)
  await menuAction(page, 'Edit tags')
  for (const tag of ['e2e-rail-first', 'e2e-rail-second']) {
    await page.getByRole('combobox', {name: 'Add tag'}).fill(tag)
    await page.getByRole('button', {name: 'Add', exact: true}).click()
    await expect(page.getByRole('complementary', {name: 'Edit tags panel'})
      .getByRole('button', {name: tag, exact: true})).toBeVisible()
  }
  await expect.poll(async () => (await entries(context.request))
    .find(entry => entry.id === initial.get('golden-retriever.jpg').id).tags)
    .toEqual(expect.arrayContaining(['e2e-rail-first', 'e2e-rail-second']))
  await page.goto('browse/years')
  const rail = page.locator('.group-rail').first()
  await expect(rail.locator('.group-card')).toHaveCount(3)
  const settled = rail => expect.poll(() => rail.evaluate(node => {
    const max = node.scrollWidth - node.clientWidth
    const left = node.getBoundingClientRect().left
    const stops = [0, max, ...Array.from(node.querySelectorAll('.group-card'), card =>
      Math.min(max, card.getBoundingClientRect().left - left + node.scrollLeft))]
    return Math.min(...stops.map(stop => Math.abs(node.scrollLeft - stop)))
  })).toBeLessThanOrEqual(2)
  await expect(page.getByRole('button', {name: /^Next albums in /})).toHaveCount(0)
  const railBox = await rail.boundingBox()
  for (let swipe = 0; swipe < 2; swipe++) {
    const y = railBox.y + railBox.height / 3
    await touch('touchStart', [{x: railBox.x + railBox.width - 20, y, id: 0}])
    for (let step = 1; step <= 10; step++)
      await touch('touchMove', [{x: railBox.x + railBox.width - 20 - (railBox.width - 40) * step / 10, y, id: 0}])
    await touch('touchEnd', [])
  }
  await expect.poll(() => rail.evaluate(node => node.scrollLeft)).toBeGreaterThan(0)
  await settled(rail)
  const mouse = await localContext(browser, {baseURL: prefixURL, viewport: {width: 390, height: 844}})
  const mousePage = await mouse.newPage()
  const mouseWatch = watchPage(mousePage)
  await mousePage.goto('browse/years')
  const mouseRail = mousePage.locator('.group-rail').first()
  await expect(mouseRail.locator('.group-card')).toHaveCount(3)
  await mousePage.getByRole('button', {name: /^Next albums in /}).first().click()
  await mousePage.getByRole('button', {name: /^Next albums in /}).first().click()
  await expect.poll(() => mouseRail.evaluate(node => node.scrollLeft)).toBeGreaterThan(0)
  await settled(mouseRail)
  assertClean(mouseWatch)
  await mouse.close()
  const selected = rail.locator('.group-card').last()
  const selectedQuery = await selected.getAttribute('href')
  await expect.poll(() => selected.evaluate(card => {
    const rail = card.closest('.group-rail').getBoundingClientRect()
    const box = card.getBoundingClientRect()
    return box.left >= rail.left - 2 && box.right <= rail.right + 2
  })).toBe(true)
  for (const width of [320, 390, 320]) {
    await page.setViewportSize({width, height: 844})
    await expect(selected).toHaveAttribute('href', selectedQuery)
    await expect.poll(() => selected.evaluate(card => {
      const rail = card.closest('.group-rail').getBoundingClientRect()
      const box = card.getBoundingClientRect()
      return box.left >= rail.left - 2 && box.right <= rail.right + 2
    })).toBe(true)
  }
  await expect.poll(() => selected.locator('img').evaluate(image => image.naturalWidth)).toBeGreaterThan(0)
  await page.screenshot({path: '/tmp/reveries-v1-refined-rail-320.png'})
  const fonts = await page.locator('.year-sections').evaluate(node => {
    return Array.from(node.querySelectorAll('h2, strong, small, .rail-heading span'), text => {
      const before = parseFloat(getComputedStyle(text).fontSize)
      text.style.fontSize = `${before * 2}px`
      return {before, after: parseFloat(getComputedStyle(text).fontSize)}
    })
  })
  expect(fonts.length).toBeGreaterThan(0)
  for (const font of fonts) expect(font.after).toBe(font.before * 2)
  await page.setViewportSize({width: 320, height: 270})
  const years = page.locator('.year-sections')
  await expect.poll(() => years.evaluate(node => node.scrollHeight - node.clientHeight)).toBeGreaterThan(120)
  const horizontal = await rail.evaluate(node => node.scrollLeft)
  const bounds = await years.boundingBox()
  const railBounds = await rail.boundingBox()
  const top = Math.max(bounds.y, railBounds.y)
  const bottom = Math.min(bounds.y + bounds.height, railBounds.y + railBounds.height)
  expect(bottom - top).toBeGreaterThan(2)
  await page.mouse.move(bounds.x + bounds.width / 2, (top + bottom) / 2)
  await page.mouse.wheel(0, 80)
  await expect.poll(() => years.evaluate(node => node.scrollTop)).toBeGreaterThan(2)
  expect(await years.evaluate(node => node.scrollTop < node.scrollHeight - node.clientHeight - 2)).toBe(true)
  expect(await rail.evaluate(node => node.scrollLeft)).toBe(horizontal)
  await page.mouse.wheel(0, 1000)
  await expect.poll(() => years.evaluate(node => Math.abs(node.scrollHeight - node.clientHeight - node.scrollTop)))
    .toBeLessThanOrEqual(2)
  await page.setViewportSize({width: 320, height: 844})
  await page.goto(`view/${initial.get('golden-retriever.jpg').id}`)
  await menuAction(page, 'Edit tags')
  for (const tag of ['e2e-rail-first', 'e2e-rail-second'])
    await page.getByRole('button', {name: `Remove tag ${tag}`, exact: true}).click()
  await expect.poll(async () => (await entries(context.request))
    .find(entry => entry.id === initial.get('golden-retriever.jpg').id).tags
    .filter(tag => ['e2e-rail-first', 'e2e-rail-second'].includes(tag)))
    .toEqual([])
  await page.goto(`view/${initial.get('city-night.jpg').id}`)
  const zoom = page.locator('.zoomable-image')
  await expect(page.getByRole('img', {name: 'city-night.jpg'})).toBeVisible()
  const box = await page.locator('.zoomable').boundingBox()
  const y = box.y + box.height / 2
  const x = box.x + box.width / 2
  await touch('touchStart', [{x: x - 40, y, id: 0}, {x: x + 40, y, id: 1}])
  await touch('touchMove', [{x: x - 80, y, id: 0}, {x: x + 80, y, id: 1}])
  await expect(zoom).toHaveCSS('transform', /matrix\(2,/)
  await touch('touchEnd', [])
  await page.locator('.zoomable').dblclick()
  await expect(zoom).toHaveCSS('transform', /matrix\(1,/)
  for (let tap = 0; tap < 2; tap++) {
    await touch('touchStart', [{x, y, id: 0}])
    await touch('touchEnd', [])
  }
  await expect(zoom).toHaveCSS('transform', /matrix\(4,/)
  await page.locator('.zoomable').dblclick()
  await expect(zoom).toHaveCSS('transform', /matrix\(1,/)
  const originalURL = page.url()
  await touch('touchStart', [{x: x + 80, y, id: 0}])
  await touch('touchMove', [{x: x - 80, y, id: 0}])
  await touch('touchEnd', [])
  await expect(page).not.toHaveURL(originalURL)
  await page.goto(`view/${initial.get('fixture-video.webm').id}`)
  const video = page.locator('video')
  await expect(video).toBeVisible()
  const overlay = page.locator('.video-gesture')
  await overlay.tap()
  await expect.poll(() => video.evaluate(video => video.paused)).toBe(false)
  await expect(overlay).toHaveCount(0)
  const videoBox = await video.boundingBox()
  await video.click({position: {x: 20, y: videoBox.height - 20}})
  await expect.poll(() => video.evaluate(video => video.paused)).toBe(true)
  await expect(overlay).toBeVisible()
  const videoURL = page.url()
  await touch('touchStart', [{x: x - 80, y, id: 0}])
  await touch('touchMove', [{x: x + 80, y, id: 0}])
  await touch('touchEnd', [])
  await expect(page).not.toHaveURL(videoURL)
  assertClean(watch)
  await context.close()
})

/** Authenticated and prefixed phone views retain search, editing, downloads and photo scope. */
test('authenticated, prefixed, and mobile browsers expose the required search controls', async ({ browser }) => {
  const anonymous = await playwrightRequest.newContext({ baseURL: authURL })
  expect((await anonymous.get('api/database.json')).status()).toBe(401)
  await anonymous.dispose()

  const auth = await localContext(browser, {
    baseURL: authURL,
  })
  await signIn(auth, authURL, {
    username: env('AUTH_REVERIES_USER'),
    password: env('AUTH_REVERIES_PASSWORD'),
  })
  const authPage = await auth.newPage()
  const authWatch = watchPage(authPage)
  await authPage.goto('./')
  await expect(authPage.getByRole('button', {name: /^Open /})).toHaveCount(3)
  await expect(authPage.getByRole('button', {name: 'Search', exact: true})).toBeVisible()
  assertClean(authWatch)
  await auth.close()

  const prefixed = await localContext(browser, {
    baseURL: prefixURL,
    viewport: { width: 1365, height: 768 },
    permissions: ['clipboard-read', 'clipboard-write'],
  })
  const prefixPage = await prefixed.newPage()
  const prefixWatch = watchPage(prefixPage)
  const prefixRequests = []
  prefixPage.on('request', request => prefixRequests.push(request.url()))
  await prefixPage.goto('./photos?q=')
  await expect(photo(prefixPage, 'city-night.jpg')).toBeVisible()
  await prefixPage.screenshot({path: '/tmp/reveries-minimize-desktop-stream.png'})
  await search(prefixPage, 'filename:city-night.jpg')
  await expect(photo(prefixPage, 'city-night.jpg')).toBeVisible()
  await photo(prefixPage, 'city-night.jpg').click()
  await openDetails(prefixPage)
  await prefixPage.screenshot({path: '/tmp/reveries-minimize-desktop-details.png'})
  const selectedId = new URL(prefixPage.url()).pathname.split('/').at(-1)
  expect(selectedId).toMatch(/^[0-9a-f]{40}$/)
  const sharedURL = `${prefixURL}view/${selectedId}`
  await search(prefixPage, 'filename:golden-retriever.jpg')
  await expect(photo(prefixPage, 'golden-retriever.jpg')).toBeVisible()
  await expect(photo(prefixPage, 'city-night.jpg')).toHaveCount(0)
  await prefixPage.goBack()
  await prefixPage.goBack()
  await prefixPage.goBack()
  await expect(prefixPage.getByRole('img', {name: 'city-night.jpg'})).toBeVisible()
  await prefixPage.goBack()
  await expect(photo(prefixPage, 'city-night.jpg')).toBeVisible()
  await expect(photo(prefixPage, 'golden-retriever.jpg')).toHaveCount(0)
  await photo(prefixPage, 'city-night.jpg').click()
  await prefixPage.getByRole('button', { name: 'Share', exact: true }).click()
  await prefixPage.getByRole('button', { name: 'Copy link' }).click()
  await expect.poll(() => prefixPage.evaluate(() => navigator.clipboard.readText())).toBe(sharedURL)
  await prefixPage.goto(`${prefixURL}share/${selectedId}`)
  await expect(prefixPage).toHaveURL(sharedURL)
  await prefixPage.reload()
  await expect(prefixPage.getByRole('img', { name: 'city-night.jpg' })).toBeVisible()
  expect(prefixRequests.filter(url => /^https?:/.test(url) && !url.startsWith(prefixURL))).toEqual([])
  assertClean(prefixWatch)
  await prefixed.close()

  const mobile = await localContext(browser, {
    baseURL: prefixURL,
    viewport: { width: 390, height: 844 },
    isMobile: true,
    hasTouch: true,
  })
  const mobilePage = await mobile.newPage()
  const mobileWatch = watchPage(mobilePage)
  await mobilePage.goto('./photos?q=')
  await expect(photo(mobilePage, 'city-night.jpg')).toBeVisible()
  await mobilePage.screenshot({path: '/tmp/reveries-minimize-phone-stream.png'})
  await photo(mobilePage, 'city-night.jpg').click()
  await expect(mobilePage.getByRole('button', {name: 'Next photo'})).toBeVisible()
  await mobilePage.goBack()
  await expect(photo(mobilePage, 'city-night.jpg')).toBeVisible()
  await mobilePage.getByRole('button', {name: 'Browse', exact: true}).click()
  await mobilePage.getByRole('button', {name: 'Search', exact: true}).click()
  const mobileInput = mobilePage.getByRole('textbox', { name: 'Search photos, tags, places' })
  await mobileInput.focus()
  await expect(mobileInput).toBeFocused()
  await mobileInput.fill('filename:golden-retriever.jpg')
  await mobileInput.locator('..').getByRole('button', {name: 'Search', exact: true}).click()
  await expect(photo(mobilePage, 'golden-retriever.jpg')).toBeVisible()
  await photo(mobilePage, 'golden-retriever.jpg').click()
  await expect(mobilePage.getByRole('button', {name: /Next photo|Previous photo/})).toHaveCount(0)
  await expect(mobilePage.getByRole('button', {name: 'Photos', exact: true})).toBeVisible()
  await expect(mobilePage.getByRole('button', {name: 'Return'})).toHaveCount(0)
  await expect(mobilePage.locator('.gallery-bar')).toHaveJSProperty('offsetTop', 0)
  await expect(mobilePage.locator('.status-strip')).toHaveCount(0)
  await mobilePage.screenshot({path: '/tmp/reveries-minimize-phone-viewer.png'})
  await search(mobilePage, 'filename:city-night.jpg')
  await expect(photo(mobilePage, 'city-night.jpg')).toBeVisible()
  await expect(photo(mobilePage, 'golden-retriever.jpg')).toHaveCount(0)
  await mobilePage.goBack()
  await mobilePage.goBack()
  await mobilePage.goBack()
  await expect(mobilePage.getByRole('img', {name: 'golden-retriever.jpg'})).toBeVisible()
  await mobilePage.goto('./photos?q=')
  await expect(photo(mobilePage, 'city-night.jpg')).toBeVisible()
  await menuAction(mobilePage, 'Select photos')
  for (const entry of expected.initial) await photoById(mobilePage, entry.id).click()
  await expect(mobilePage.getByText('3 selected', {exact: true})).toBeVisible()
  await expect(mobilePage.getByRole('complementary')).toHaveCount(0)
  await mobilePage.getByRole('button', {name: 'Edit tags', exact: true}).click()
  const tagInput = mobilePage.getByRole('combobox', {name: 'Add tag'})
  await tagInput.fill('phone-trip')
  await mobilePage.getByRole('button', {name: 'Add', exact: true}).click()
  await expect(mobilePage.getByText('phone-trip added to 3 photos.')).toBeVisible()
  await expect.poll(async () => (await entries(mobile.request)).filter(entry => entry.tags?.includes('phone-trip'))
    .map(entry => entry.id).sort()).toEqual(expected.initial.map(entry => entry.id).sort())
  await expect(mobilePage.getByText('Loading photos…', {exact: true})).toHaveCount(0)
  await expect(mobilePage.getByRole('complementary')).toHaveJSProperty('offsetHeight', 422)
  await mobilePage.screenshot({path: '/tmp/reveries-minimize-phone-tags.png'})
  await mobilePage.getByRole('button', {name: 'Done', exact: true}).click()
  await search(mobilePage, 'tag:phone-trip')
  await expect(mobilePage).toHaveURL(/\/search\/tag%3Aphone-trip$/)
  await expect(mobilePage.getByText('3 photos', {exact: true})).toBeVisible()
  await mobilePage.locator('.search-caption').getByRole('button', {name: 'Select photos', exact: true}).click()
  await photo(mobilePage, 'city-night.jpg').click()
  await expect(mobilePage.getByText('1 selected', {exact: true})).toBeVisible()
  await mobilePage.goBack()
  await expect(mobilePage.getByRole('button', {name: 'Settings', exact: true})).toBeVisible()
  await expect(mobilePage.getByText('1 selected', {exact: true})).toHaveCount(0)
  await mobilePage.goForward()
  await photo(mobilePage, 'city-night.jpg').click()
  await expect(mobilePage.getByRole('img', {name: 'city-night.jpg'})).toBeVisible()
  assertClean(mobileWatch)
  await mobile.close()
})

/** Source add, change, and removal update the mounted browser through the real server watcher. */
test('server source watching imports every change and reloads the open browser', async ({ browser }) => {
  const context = await localContext(browser, { baseURL: env('LOCAL_WATCH_URL') })
  const page = await context.newPage()
  const watch = watchPage(page)
  const source = env('LOCAL_WATCH_SOURCE_DIR')
  const stream = page.waitForResponse(response => response.url().endsWith('/api/events/stream'))
  await page.goto('./photos?q=')
  expect((await stream).status()).toBe(200)
  await expect(page.getByRole('button', { name: /^Open / })).toHaveCount(1)
  await expect(photo(page, 'golden-retriever.jpg')).toBeVisible()

  copyFileSync(env('LOCAL_CITY_FIXTURE'), path.join(source, 'city-night.jpg'))
  const city = photo(page, 'city-night.jpg').locator('img')
  await expect(city).toHaveAttribute(
    'src', new RegExp(initial.get('city-night.jpg').id.slice(4)),
    { timeout: 25_000 },
  )
  await expect(page.getByRole('button', { name: /^Open / })).toHaveCount(2)

  copyFileSync(env('LOCAL_MOUNTAIN_FIXTURE'), path.join(source, 'city-night.jpg'))
  await expect(photoById(page, expected.changed.id).locator('img')).toHaveAttribute(
    'src', new RegExp(expected.changed.id.slice(4)), { timeout: 25_000 },
  )

  unlinkSync(path.join(source, 'golden-retriever.jpg'))
  await expect(photo(page, 'golden-retriever.jpg'))
    .toHaveCount(0, { timeout: 25_000 })
  expect((await entries(context.request)).map(entry => entry.id)).toEqual([expected.changed.id])
  assertClean(watch)
  await context.close()
})

/** Imported media and tag writes survive restart and retain incremental source updates. */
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

  const context = await localContext(browser, { baseURL })
  const page = await context.newPage()
  const second = await context.newPage()
  const pageWatch = watchPage(page)
  const secondWatch = watchPage(second)
  await Promise.all([page.goto('./photos?q='), second.goto('./photos?q=')])
  await expect(page.getByRole('button', { name: /^Open / })).toHaveCount(3)

  await expect(photo(page, 'fixture-video.webm')).toContainText('00:01')
  const dogButton = photo(page, 'golden-retriever.jpg')
  await dogButton.focus()
  await expect(dogButton).toBeFocused()
  await dogButton.press('Enter')
  await expect(page).toHaveURL(new RegExp(`/view/${initial.get('golden-retriever.jpg').id}$`))
  await expect(page.getByRole('img', { name: 'golden-retriever.jpg' })).toBeVisible()
  await openDetails(page)
  const download = page.getByRole('link', { name: 'Download', exact: true })
  const downloadURL = await download.getAttribute('href')
  expect(downloadURL).toContain('sources/source/golden-retriever.jpg')
  const source = await request.get(downloadURL)
  expect.soft(source.status(), `browser download URL ${downloadURL}`).toBe(200)
  const canonicalSource = await request.get('api/sources/source/golden-retriever.jpg')
  expect(canonicalSource.status()).toBe(200)
  expect(createHash('sha1').update(await canonicalSource.body()).digest('hex')).toBe(
    initial.get('golden-retriever.jpg').id,
  )
  const shareURL = new URL(`share/${initial.get('golden-retriever.jpg').id}`, baseURL).href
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
  await expect(page.getByRole('link', { name: 'Download', exact: true })).toBeVisible()
  await expect(page.getByText('Duration 00:01', { exact: true })).toBeVisible()
  await expect(page.getByText(/NaN/)).toHaveCount(0)

  await page.goto('./')
  await search(page, 'filename:golden-retriever.jpg')
  await expect(photo(page, 'golden-retriever.jpg')).toBeVisible()
  await expect(page.getByRole('button', { name: /^Open / })).toHaveCount(1)
  await page.goto('./')
  const searched = page.waitForResponse(response =>
    new URL(response.url()).pathname.endsWith('/api/search.json') &&
    new URL(response.url()).searchParams.get('q') === 'dog')
  await search(page, 'dog', 'button')
  const semanticResponse = await searched
  expect(semanticResponse.status()).toBe(200)
  expect((await semanticResponse.json()).items.map(item => item.id)).toContain(initial.get('golden-retriever.jpg').id)
  await expect(photo(page, 'golden-retriever.jpg')).toBeVisible()

  await search(page, 'broken', 'button')
  await expect(page.getByText('Search cannot see what is in the photos right now.')).toBeVisible()
  await search(page, 'dog', 'button')
  await expect(page.getByText('Search cannot see what is in the photos right now.')).toHaveCount(0)
  await expect(photo(page, 'golden-retriever.jpg')).toBeVisible()

  const stream = second.waitForResponse(response => response.url().endsWith('/api/events/stream'))
  await Promise.all([
    page.goto(`view/${initial.get('golden-retriever.jpg').id}`),
    second.goto(`view/${initial.get('golden-retriever.jpg').id}`),
  ])
  expect((await stream).status()).toBe(200)
  await Promise.all([openDetails(page), openDetails(second)])
  await menuAction(page, 'Edit tags')
  const tagInput = page.getByRole('combobox', { name: 'Add tag' })
  await tagInput.fill('s22-shared')
  await tagInput.press('Enter')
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
  await context.close()

  const control = await playwrightRequest.newContext({ baseURL: controlURL })
  const before = await (await control.get('health')).json()
  const restarted = await control.post('restart')
  expect(restarted.status()).toBe(200)
  const restart = await restarted.json()
  expect(restart.previous).toBe(before.pid)
  expect(restart.pid).not.toBe(before.pid)

  const restoredContext = await localContext(browser, { baseURL: prefixURL, viewport: { width: 1365, height: 768 } })
  const restored = await restoredContext.newPage()
  const restoredWatch = watchPage(restored)
  await restored.goto(`view/${initial.get('golden-retriever.jpg').id}`)
  await openDetails(restored)
  await expect(restored.getByRole('button', { name: 's22-shared', exact: true })).toBeVisible()
  await expect(restored.getByRole('button', { name: 's22-mcp', exact: true })).toBeVisible()

  await restored.goto('./photos?q=')
  await importSources(control)
  copyFileSync(env('LOCAL_BEACH_FIXTURE'), path.join(sourceDir, expected.added.filename))
  expect(await importSources(control)).toBe('imported 1 files, extracted 1, database 4 entries')
  await expect(photo(restored, 'beach-sunset.jpg')).toBeVisible()

  const cityImage = photo(restored, 'city-night.jpg').locator('img')
  await expect(cityImage).toHaveAttribute('src', new RegExp(initial.get('city-night.jpg').id.slice(4)))
  copyFileSync(env('LOCAL_MOUNTAIN_FIXTURE'), path.join(sourceDir, expected.changed.filename))
  expect(await importSources(control)).toBe('imported 2 files, extracted 2, database 4 entries')
  await expect(photoById(restored, expected.changed.id).locator('img')).toHaveAttribute('src', new RegExp(expected.changed.id.slice(4)))

  unlinkSync(path.join(sourceDir, 'golden-retriever.jpg'))
  expect(await importSources(control)).toBe('imported 2 files, extracted 1, database 3 entries')
  await expect(photo(restored, 'golden-retriever.jpg')).toHaveCount(0)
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
