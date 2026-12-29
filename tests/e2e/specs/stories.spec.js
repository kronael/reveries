import { test, expect } from '@playwright/test'
import { randomUUID } from 'node:crypto'
import { signIn } from '../sign-in.js'

const baseURL = process.env.STORIES_REVERIES_URL
if (!baseURL) throw new Error('STORIES_REVERIES_URL is required for stories.spec.js')

const owner = { username: process.env.AUTH_REVERIES_USER, password: process.env.AUTH_REVERIES_PASSWORD }
const member = { username: process.env.AUTH_AGENT_USER, password: process.env.AUTH_AGENT_PASSWORD }
const phone = { viewport: { width: 390, height: 844 }, isMobile: true, hasTouch: true }
const tv = { viewport: { width: 1440, height: 900 } }

const months = ['December 2025', 'January 2026', 'February 2026', 'April 2026', 'May 2026', 'June 2026']
const story = month => `(story:"${month}") order by date asc`
// What a member must never receive: the hidden files, and the month that holds only one of them.
const hiddenWords = ['secret', '2026-03', 'March 2026']

/** The photo ids by file name, as the owner sees them. */
async function photoIds(context) {
  const { data } = await (await context.request.get('api/database.json')).json()
  return Object.fromEntries(data.map(entry => [entry.files[0].filename.replace('.jpg', ''), entry.id]))
}

/** A member's browser, which keeps every text it receives and every origin it asks. */
async function visit(browser, device) {
  const context = await browser.newContext({ baseURL, ...device })
  await signIn(context, baseURL, member)
  const origins = new Set()
  const bodies = []
  context.on('request', request => {
    if (request.url().startsWith('http')) origins.add(new URL(request.url()).origin)
  })
  context.on('response', response => {
    if (/json|html/.test(response.headers()['content-type'] ?? '')) {
      bodies.push(response.text().catch(() => ''))
    }
  })
  const page = await context.newPage()

  async function leaveNoTrace() {
    const seen = (await Promise.all(bodies)).join('\n') + await page.content()
    for (const word of [...hiddenWords, ...secretIds]) expect(seen).not.toContain(word)
    expect([...origins]).toEqual([new URL(baseURL).origin])
    await context.close()
  }

  return { context, page, leaveNoTrace }
}

let ids
let secretIds

test.beforeAll(async ({ browser }) => {
  const context = await browser.newContext({ baseURL })
  await signIn(context, baseURL, owner)
  ids = await photoIds(context)
  secretIds = [ids['secret-june'], ids['secret-march']]
  async function tag(targetIds, value) {
    const response = await context.request.post('api/events', { data: {
      type: 'userAction', id: randomUUID(), targetIds, actions: [{ action: 'addTag', value }],
    } })
    expect(response.status()).toBe(201)
  }
  await tag(secretIds, 'hidden')
  await tag([ids['june-2'], ids['may-2'], ids['secret-june']], 'dog')
  await context.close()
})

const rows = page => page.locator('.year-sections section')
const row = (page, title) => rows(page).filter({ has: page.getByRole('heading', { name: title, exact: true }) })
const pictures = (page, title) => page.getByRole('link', { name: new RegExp(`^Open photo \\d+ from ${title}$`) })
const picture = (page, title, name) => row(page, title).locator(`[data-group="${ids[name]}"]`)
const showing = (page, name, query) => expect(page).toHaveURL(url =>
  url.pathname.endsWith(`/view/${ids[name]}`) && (!query || url.searchParams.get('q') === query))
const onEndCard = (page, key) => expect(page).toHaveURL(url =>
  url.pathname.endsWith('/after') && url.searchParams.get('q') === story(key))

/** One finger moves left across the middle of the element, then rests, so the swipe does not fling. */
async function swipeLeft(page, target) {
  const box = await target.boundingBox()
  const client = await page.context().newCDPSession(page)
  const y = box.y + box.height / 2
  const touch = (type, x) => client.send('Input.dispatchTouchEvent',
    { type, touchPoints: type === 'touchEnd' ? [] : [{ x, y }] })
  await touch('touchStart', box.x + box.width * 0.8)
  for (const part of [0.65, 0.5, 0.35, 0.2]) await touch('touchMove', box.x + box.width * part)
  await page.waitForTimeout(200)
  await touch('touchEnd')
  await client.detach()
}

test('the owner sees the hidden photos that a member does not', async ({ browser }) => {
  const context = await browser.newContext({ baseURL })
  await signIn(context, baseURL, owner)
  const sections = async params => (await (await context.request.get(
    `api/suggest.json?${new URLSearchParams(params)}`)).json()).sections
  expect((await sections({ browse: 'stories' })).map(({ title, count }) => `${title} ${count}`))
    .toEqual(['December 2025 1', 'January 2026 1', 'February 2026 1', 'March 2026 1',
      'April 2026 2', 'May 2026 3', 'June 2026 5'])
  expect((await sections({ browse: 'after', q: story('2026-02') }))[0].title).toBe('Next · March 2026')
  await context.close()
})

test('a member walks through stories on a phone by touch', async ({ browser }) => {
  const { page, leaveNoTrace } = await visit(browser, phone)

  await page.goto('browse/years')
  await page.getByRole('button', { name: 'Stories', exact: true }).tap()
  await expect(rows(page).getByRole('heading')).toHaveText(months)
  await expect(row(page, 'June 2026')).toContainText('4 photos')
  const june = page.getByLabel('June 2026 groups')
  await june.scrollIntoViewIfNeeded()
  await expect(pictures(page, 'June 2026')).toHaveCount(4)
  await swipeLeft(page, june)
  await expect.poll(() => june.evaluate(node => node.scrollLeft)).toBeGreaterThan(0)

  await picture(page, 'May 2026', 'may-1').tap()
  await showing(page, 'may-1', story('2026-05'))
  const viewer = page.locator('.viewer-media')
  const next = page.getByRole('button', { name: 'Next photo' })
  for (const name of ['may-2', 'may-3']) {
    await expect(next).toBeEnabled()
    await swipeLeft(page, viewer)
    await showing(page, name)
  }
  await expect(next).toBeEnabled()
  await swipeLeft(page, viewer)
  await onEndCard(page, '2026-05')
  await expect(rows(page).getByRole('heading').first()).toHaveText('Next · June 2026')

  await pictures(page, 'June 2026').first().tap()
  await showing(page, 'june-1', story('2026-06'))
  await page.goBack()
  await onEndCard(page, '2026-05')
  await page.goBack()
  await showing(page, 'may-3')
  await page.goBack()
  // The rows come back with the frame on the photo seen last, as every list does.
  await expect(picture(page, 'May 2026', 'may-3')).toBeFocused()

  // The end card before the hidden month goes straight to the month after it.
  await page.goto(`after?${new URLSearchParams({ q: story('2026-02') })}`)
  await expect(rows(page).getByRole('heading').first()).toHaveText('Next · April 2026')
  await expect(pictures(page, 'April 2026')).toHaveCount(2)

  await leaveNoTrace()
})

test('a link to a hidden photo shows a member nothing', async ({ browser }) => {
  const context = await browser.newContext({ baseURL })
  await signIn(context, baseURL, member)
  for (const id of secretIds) expect((await context.request.get(`api/entry/${id}`)).status()).toBe(404)
  const page = await context.newPage()
  await page.goto(`view/${secretIds[1]}?${new URLSearchParams({ q: story('2026-03') })}`)
  await expect(page.getByRole('button', { name: 'Photos' })).toBeVisible()
  await expect(page.locator('.viewer img')).toHaveCount(0)
  await context.close()
})

test('a member walks through stories on a TV with keys only', async ({ browser }) => {
  const { page, leaveNoTrace } = await visit(browser, tv)
  const press = key => page.keyboard.press(key)

  await page.goto('browse/years')
  const stories = page.getByRole('button', { name: 'Stories', exact: true })
  await expect(stories).toBeVisible()
  await expect(page.locator('a.group-card').first()).toBeVisible()
  await press('ArrowDown')
  await press('ArrowUp')
  await expect(page.getByRole('button', { name: 'Years', exact: true })).toBeFocused()
  await press('ArrowRight')
  await expect(stories).toBeFocused()
  await press('Enter')
  await expect(pictures(page, 'December 2025')).toHaveCount(1)

  await press('ArrowDown')
  await expect(row(page, 'December 2025').locator('a.group-card:focus')).toHaveCount(1)
  const walk = async (key, passed) => {
    for (const month of passed) {
      await press(key)
      await expect(row(page, month).locator('a.group-card:focus')).toBeInViewport({ ratio: 1 })
    }
  }
  await walk('ArrowDown', months.slice(1))
  await walk('ArrowUp', months.slice(0, -1).reverse())
  await walk('ArrowDown', months.slice(1))
  await expect(picture(page, 'June 2026', 'june-1')).toBeFocused()
  await press('ArrowRight')
  await expect(picture(page, 'June 2026', 'june-2')).toBeFocused()
  await press('ArrowUp')
  await expect(picture(page, 'May 2026', 'may-2')).toBeFocused()
  await press('ArrowDown')
  await expect(picture(page, 'June 2026', 'june-2')).toBeFocused()
  await press('ArrowUp')
  await press('ArrowLeft')
  await expect(picture(page, 'May 2026', 'may-1')).toBeFocused()

  await press('Enter')
  await showing(page, 'may-1', story('2026-05'))
  const forward = page.getByRole('button', { name: 'Next photo' })
  for (const name of ['may-2', 'may-3']) {
    await expect(forward).toBeEnabled()
    await press('ArrowRight')
    await showing(page, name)
  }
  await expect(forward).toBeEnabled()
  await press('ArrowRight')
  await onEndCard(page, '2026-05')
  await expect(pictures(page, 'June 2026')).toHaveCount(4)
  await press('ArrowDown')
  const next = pictures(page, 'June 2026').first()
  await expect(next).toBeFocused()
  await press('Enter')
  await showing(page, 'june-1', story('2026-06'))
  await press('Escape')
  await onEndCard(page, '2026-05')
  await expect(next).toBeFocused()
  await leaveNoTrace()
})

test('a member sees a search as stories and drops the search on a photo', async ({ browser }) => {
  const { page, leaveNoTrace } = await visit(browser, phone)

  await page.goto('photos?q=tag%3Adog')
  await page.getByRole('button', { name: 'Actions', exact: true }).tap()
  await page.getByRole('button', { name: 'Show as stories', exact: true }).tap()
  await expect(rows(page).getByRole('heading')).toHaveText(['May 2026', 'June 2026'])
  for (const month of ['June 2026', 'May 2026']) await expect(row(page, month)).toContainText('1 photo')
  await picture(page, 'June 2026', 'june-2').tap()
  await showing(page, 'june-2', '(story:"2026-06") (tag:dog) order by date asc')
  const search = page.getByRole('button', { name: 'Tag dog ×' })
  await search.tap()
  await showing(page, 'june-2', story('2026-06'))
  await expect(search).toHaveCount(0)
  await leaveNoTrace()
})
