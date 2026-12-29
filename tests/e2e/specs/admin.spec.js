import { signIn } from '../sign-in.js'
import { test, expect, request as playwrightRequest } from '@playwright/test'

/**
 * The admin page of the gallery configured with users. Like auth.spec.js it
 * runs against AUTH_REVERIES_URL and skips without it.
 */

const url = process.env.AUTH_REVERIES_URL
const baseURL = url && (url.endsWith('/') ? url : `${url}/`)
const owner = {
  username: process.env.AUTH_REVERIES_USER,
  password: process.env.AUTH_REVERIES_PASSWORD,
}
const agent = {
  username: process.env.AUTH_AGENT_USER,
  password: process.env.AUTH_AGENT_PASSWORD,
}

test.describe('the admin page', () => {
  test.skip(!url, 'AUTH_REVERIES_URL is not set')

  test('a user without admin is refused', async () => {
    const context = await playwrightRequest.newContext({
      baseURL,
      httpCredentials: { ...agent, send: 'always' },
    })

    expect((await context.get('admin/')).status()).toBe(403)
    expect((await context.post('admin/users', { form: { username: 'mallory' } })).status()).toBe(403)
    await context.dispose()
  })

  for (const width of [320, 390]) test(`fits a ${width} px phone with no sideways page scroll`, async ({ browser }) => {
    const context = await browser.newContext({
      baseURL,
      viewport: { width, height: 844 },
    })
    await signIn(context, baseURL, owner)
    const page = await context.newPage()
    for (const [path, heading] of [['admin/', /^Users/], ['admin/users/agent', 'agent'],
      ['admin/create-user', 'Create user'], ['admin/invites', /^Invites/], ['admin/links', /^Links/],
      ['admin/access', 'Who sees what']]) {
      await page.goto(path)
      await expect(page.getByRole('heading', { level: 1, name: heading })).toBeVisible()
      const widths = await page.evaluate(() => ({
        page: document.documentElement.scrollWidth,
        window: window.innerWidth,
      }))
      expect(widths.page, path).toBeLessThanOrEqual(widths.window)
      if (path === 'admin/create-user') {
        const label = page.locator('label').filter({ has: page.getByRole('checkbox', { name: 'Admin' }) })
        expect((await label.boundingBox()).height).toBeGreaterThanOrEqual(44)
      }
    }
    const region = page.getByRole('region', { name: 'How many photos each user sees. A guest has no account.' })
    await region.focus()
    await expect(region).toBeFocused()
    await expect(region.getByRole('table')).toBeVisible()
    const first = region.getByRole('rowheader').first()
    expect((await first.boundingBox()).width).toBeGreaterThanOrEqual(112)
    await context.close()
  })
})
