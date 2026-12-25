import { readFileSync } from 'node:fs'
import { createHash } from 'node:crypto'
import { test, expect } from '@playwright/test'

if (!process.env.DEMO_DIR || !process.env.DEMO_PHASE) {
  throw new Error('DEMO_DIR and DEMO_PHASE must come from make test-demo')
}
const expected = JSON.parse(readFileSync(`${process.env.DEMO_DIR}/expected.json`, 'utf8'))
const ids = expected.ids
const people = JSON.parse(readFileSync('tests/fixtures/demo/manifest.json', 'utf8')).people_cases
const photo = (page, name) => page.locator(`[data-photo="${ids[name]}"] > button[aria-label^="Open "]`)

async function settled(page) {
  await expect(page.getByText('Loading photos…', { exact: true })).toHaveCount(0)
  await expect(page.getByRole('alert')).toHaveCount(0)
}

async function action(page, name) {
  await settled(page)
  const button = page.getByRole('button', { name, exact: true })
  if (!(await button.isVisible())) {
    await page.getByRole('button', { name: 'Actions', exact: true }).click()
  }
  await button.click()
}

async function details(page) {
  await action(page, 'Details')
  await expect(page.locator('.viewer')).toHaveAttribute('data-details')
}

async function search(page, query) {
  await page.getByRole('button', { name: 'Search', exact: true }).click()
  const input = page.getByRole('textbox', { name: 'Search photos, tags, places' })
  await input.fill(query)
  await input.press('Enter')
  await expect(page).toHaveURL(/\/search\//)
  await settled(page)
}

async function contextFor(browser, baseURL, mobile = false) {
  const context = await browser.newContext({
    baseURL, viewport: mobile ? { width: 390, height: 844 } : { width: 1365, height: 900 },
    isMobile: mobile, hasTouch: mobile,
    permissions: ['clipboard-read', 'clipboard-write'],
  })
  await context.route('**/*', route => {
    const url = new URL(route.request().url())
    if (url.hostname === '127.0.0.1' || url.hostname === 'localhost') return route.continue()
    if (url.hostname.endsWith('.tile.openstreetmap.org')) return route.fulfill({
      contentType: 'image/png',
      body: Buffer.from('iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAQAAAC1HAwCAAAAC0lEQVR42mP8/x8AAwMCAO+/l9sAAAAASUVORK5CYII=', 'base64'),
    })
    return route.abort()
  })
  return context
}

if (process.env.DEMO_PHASE === 'restart') {
  test('demo tag edits survive a native server restart on desktop and phone', async ({ browser, baseURL }) => {
    for (const mobile of [false, true]) {
      const context = await contextFor(browser, baseURL, mobile)
      const page = await context.newPage()
      await page.goto(`view/${ids['2021/Food/pizza.jpg']}`)
      await details(page)
      await expect(page.getByRole('button', { name: 'demo-persist', exact: true })).toBeVisible()
      await expect(page.getByRole('button', { name: 'demo-persist-phone', exact: true })).toBeVisible()
      await page.goto('browse/people')
      for (const title of [expected.people.named, 'Demo C']) {
        await expect(page.locator('.group-card').getByText(title, { exact: true }).first()).toBeVisible()
      }
      await context.close()
    }
  })
} else {
  test('Commons demo covers categories, real media, edits and slideshow on desktop and phone', async ({ browser, baseURL, request }) => {
    test.setTimeout(220_000)
    const unnamed = {}
    const sections = await (await request.get('api/suggest.json?browse=people&limit=48')).json()
    expect(sections.sections).toHaveLength(sections.total)
    for (const section of sections.sections) {
      const groups = await (await request.get(`api/suggest.json?${new URLSearchParams({
        browse: 'people', section: section.key, limit: 48,
      })}`)).json()
      expect(groups.groups).toHaveLength(groups.total)
      for (const card of groups.groups.filter(card => card.title === 'Unnamed person')) {
        const result = await (await request.get(`api/search.json?${
          new URLSearchParams({ q: card.query, limit: 1000 })
        }`)).json()
        for (const [slug, names] of Object.entries(people.identities)) {
          if (names.some(name => result.items.some(item => item.id === ids[name]))) unnamed[slug] ??= card.key
        }
      }
    }
    const unnamedCard = Object.entries(unnamed).find(([slug]) => slug !== expected.people.named)?.[1]
    expect(unnamedCard).toBeTruthy()
    for (const mobile of [false, true]) {
      const context = await contextFor(browser, baseURL, mobile)
      const page = await context.newPage()
      const problems = []
      page.on('pageerror', error => problems.push(String(error)))
      page.on('response', response => {
        if (response.status() >= 400) problems.push(`${response.status()} ${response.url()}`)
      })
      await page.goto('./')
      const categories = page.getByRole('navigation', { name: 'Photo categories' })
      for (const name of ['Years', 'People', 'Stories', 'Trips', 'Albums', 'Places', ...mobile ? [] : ['All photos']]) {
        await expect(categories.getByRole('button', { name, exact: true })).toBeVisible()
      }
      for (const [category, titles] of [
        ['people', ['Demo A', 'Demo B', expected.people.named]], ['trips', ['Paris']],
        ['places', ['Paris', 'Melbourne', 'Wenduine']],
      ]) {
        await page.goto(`browse/${category}`)
        for (const title of titles) {
          await expect(page.locator('.group-card').getByText(title, { exact: true }).first()).toBeVisible()
        }
      }
      await page.goto('browse/people')
      if (!mobile) {
        const card = page.locator(`[data-group="${unnamedCard}"]`)
        await expect(card).toContainText('Unnamed person')
        await card.click()
        await settled(page)
        page.once('dialog', dialog => dialog.accept('Demo C'))
        const saved = page.waitForResponse(response =>
          response.url().endsWith('/api/events') && response.request().method() === 'POST')
        await action(page, 'Name this person')
        expect((await saved).status()).toBe(201)
        await page.getByRole('button', { name: 'Actions', exact: true }).click()
        await expect(page.getByRole('button', { name: /^Tag changes/ })).toHaveCount(0)
        await page.getByRole('button', { name: 'Actions', exact: true }).click()
        await page.locator('[data-photo] > button[aria-label^="Open "]').first().click()
        await action(page, 'Edit tags')
        const tags = page.getByRole('complementary', { name: 'Edit tags panel' })
        await expect(tags).toBeVisible()
        await expect(tags.locator('.chips button').filter({ hasText: /^(Sending|Retry) / })).toHaveCount(0)
        await page.goto('browse/people')
      }
      await expect(page.locator('.group-card').getByText('Demo C', { exact: true }).first()).toBeVisible()
      await page.goto('./')
      await categories.getByRole('button', { name: 'Albums', exact: true }).click()
      const folder = page.locator('[data-group="folder:family/beach"]')
      await expect(folder).toContainText('family/beach')
      await expect(folder).toContainText('2 items')
      await folder.click()
      await expect(page.locator('.page-title')).toContainText('family/beach')
      await expect(photo(page, 'family/beach/wenduine.jpg')).toBeVisible()
      await expect(page.locator('[data-photo]')).toHaveCount(2)
      const copied = page.url()
      expect(new URL(copied).searchParams.get('q')).toBe('(year:2023) (path:"family/beach")')
      const linked = await context.newPage()
      await linked.goto(copied)
      await expect(photo(linked, 'family/beach/wenduine.jpg')).toBeVisible()
      await expect(linked.locator('[data-photo]')).toHaveCount(2)
      await linked.close()
      await page.goto('./')
      await page.getByRole('button', { name: 'Settings', exact: true }).click()
      await page.getByText('Debug', { exact: true }).click()
      await page.getByRole('checkbox', { name: 'Show annotations' }).check()
      await page.getByRole('button', { name: 'Settings', exact: true }).click()
      await page.goto(`view/${ids['People/together.jpg']}`)
      await details(page)
      await expect(page.getByRole('heading', { name: 'Debug annotations' })).toBeVisible()
      await expect(page.getByRole('button', { name: 'Find similar face 1', exact: true })).toBeVisible()
      await expect(page.locator('.annotations')).toBeVisible()
      await page.goto(`view/${ids['2019/Animals/dog-1.jpg']}`)
      await details(page)
      await expect(page.getByText(/^dog \(/)).toBeVisible()
      await page.goto(`view/${ids['2021/Mountains/panorama.jpg']}`)
      const image = page.locator('.zoomable-image')
      await expect(image).toBeVisible()
      await page.locator('.zoomable').dblclick()
      await expect(image).not.toHaveCSS('transform', 'matrix(1, 0, 0, 1, 0, 0)')
      if (!mobile) await expect(image.locator('img:not([aria-hidden])')).toHaveAttribute('src', /api\/sources\//)
      await details(page)
      const download = page.getByRole('link', { name: 'Download', exact: true })
      const source = await request.get(await download.getAttribute('href'))
      expect(source.status()).toBe(200)
      expect(createHash('sha1').update(await source.body()).digest('hex')).toBe(ids['2021/Mountains/panorama.jpg'])
      for (const name of ['2023/Names/café 東京 [1] #?.jpg', '2023/Formats/coast.heic']) {
        await page.goto(`view/${ids[name]}`)
        await details(page)
        const original = await request.get(await page.getByRole('link', { name: 'Download', exact: true }).getAttribute('href'))
        expect(original.status()).toBe(200)
        expect(createHash('sha1').update(await original.body()).digest('hex')).toBe(ids[name])
      }
      await page.goto(`view/${ids['2023/Formats/coast.heic']}`)
      await expect(page.locator('.zoomable-image')).toBeVisible()
      await expect.poll(() => page.locator('.zoomable-image img:not([aria-hidden])').evaluate(img => img.naturalWidth)).toBeGreaterThan(0)
      for (const name of ['2023/Video/waves-h264.mp4', '2023/Video/waves-vp9.webm']) {
        await page.goto(`view/${ids[name]}`)
        const video = page.locator('video')
        await expect(video).toBeVisible()
        await expect(video).toHaveAttribute('poster', /image-preview-/)
        await expect(video.locator('source')).toHaveAttribute('src', /video-preview-720\.mp4$/)
        expect(await video.evaluate(video => video.controls)).toBe(true)
        await video.evaluate(video => video.play())
        await expect.poll(() => video.evaluate(video => video.currentTime)).toBeGreaterThan(0.1)
        await video.evaluate(video => video.pause())
        await expect.poll(() => video.evaluate(video => video.paused)).toBe(true)
      }
      await page.goto('map?lat=48.86&lng=2.33&zoom=6')
      await expect(page.locator('.cluster-pill')).toHaveText('5')
      await expect(page.locator('.leaflet-marker-icon')).toHaveCount(2)
      await page.locator('.cluster-pill').click()
      await expect(page.locator('.leaflet-popup img')).toHaveCount(5)
      await page.goto('map?lat=-37.864&lng=144.974&zoom=12')
      await expect(page.locator('.leaflet-marker-icon')).toHaveCount(3)
      await page.goto('./')
      await search(page, 'semantic:"a dog"')
      await expect(photo(page, '2019/Animals/dog-1.jpg')).toBeVisible()
      await page.goto('photos?q=path%3A%22trips%2Fbeach%22%20order%20by%20date%20asc')
      await expect(photo(page, 'trips/beach/st-kilda.jpg')).toBeVisible()
      await page.getByRole('button', { name: 'Play slideshow', exact: true }).click()
      await expect(page.getByRole('main', { name: 'Slideshow' })).toBeVisible()
      const currentSlide = page.locator('.slideshow img:not(.leaving)')
      await expect(currentSlide).toHaveAttribute('alt', new RegExp(ids['trips/beach/st-kilda.jpg']))
      await page.getByRole('button', { name: 'Pause', exact: true }).click()
      await page.getByRole('button', { name: 'Next', exact: true }).click()
      await expect(currentSlide).toHaveAttribute('alt', new RegExp(ids['trips/beach/st-kilda-near.jpg']))
      await page.getByRole('button', { name: 'Play', exact: true }).click()
      await expect(currentSlide).toHaveAttribute('alt', new RegExp(ids['trips/beach/st-kilda-bright.jpg']), { timeout: 2500 })
      await page.getByRole('button', { name: 'Pause', exact: true }).click()
      await page.getByRole('button', { name: 'Previous', exact: true }).click()
      await expect(currentSlide).toHaveAttribute('alt', new RegExp(ids['trips/beach/st-kilda-near.jpg']))
      await page.getByRole('button', { name: 'Open', exact: true }).click()
      await expect(page).toHaveURL(new RegExp(`/view/${ids['trips/beach/st-kilda-near.jpg']}`))
      {
        const addedTag = mobile ? 'demo-persist-phone' : 'demo-persist'
        await page.goto(`photos?${new URLSearchParams({ q: `id:${ids['2021/Food/pizza.jpg']}` })}`)
        await expect(photo(page, '2021/Food/pizza.jpg')).toBeVisible()
        await settled(page)
        await action(page, 'Select photos')
        await photo(page, '2021/Food/pizza.jpg').click()
        await expect(page.getByText('1 selected', { exact: true })).toBeVisible()
        const second = await context.newPage()
        await second.goto(`view/${ids['2021/Food/pizza.jpg']}`)
        await details(second)
        await action(page, 'Edit tags')
        const tag = page.getByRole('combobox', { name: 'Add tag' })
        await tag.fill(addedTag)
        await tag.press('Enter')
        await expect(second.getByRole('button', { name: addedTag, exact: true })).toBeVisible()
        await second.close()
      }
      expect(problems).toEqual([])
      await context.close()
    }
  })
}
