import { signIn } from '../sign-in.js'
import { test, expect, request as playwrightRequest } from '@playwright/test'

/**
 * Access control of a gallery configured with users and `deny all`.
 *
 * The server under test is AUTH_REVERIES_URL, not REVERIES_URL: the other specs
 * run against an open gallery. `make e2e-local` starts both. Without the
 * variable the specs skip, so an instance that is open on purpose is not
 * failed for it.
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

test.describe('a gallery with users', () => {
  test.skip(!url, 'AUTH_REVERIES_URL is not set')
  test.use({ baseURL })

  const anonymous = async (extraHTTPHeaders = {}) =>
    playwrightRequest.newContext({ baseURL, extraHTTPHeaders })

  const asUser = async ({ username, password }) =>
    playwrightRequest.newContext({
      baseURL,
      httpCredentials: { username, password, send: 'always' },
    })

  test('a request without credentials is challenged', async () => {
    const context = await anonymous()
    const response = await context.get('api/database.json')

    expect(response.status()).toBe(401)
    expect(response.headers()['www-authenticate']).toBe('Basic realm="HomeGallery"')
    expect(await response.text()).toContain('type="password"')
    await context.dispose()
  })

  test('the sign-in page is open without credentials', async () => {
    const context = await anonymous()
    const response = await context.get('auth/sign-in')

    expect(response.status()).toBe(200)
    expect(await response.text()).toContain('type="password"')
    await context.dispose()
  })

  test('a browser signs in with a password and signs out from Account', async ({ page }) => {
    const response = await page.goto('./')
    expect(response.status()).toBe(200)
    expect(response.headers()['www-authenticate']).toBeUndefined()
    for (const [label, path] of [['Privacy', 'privacy'], ['Terms', 'terms']]) {
      const link = page.getByRole('link', { name: label })
      const policy = await page.request.get(await link.getAttribute('href'))
      expect(policy.status()).toBe(200)
      expect(new URL(policy.url()).pathname).toBe(new URL(path, baseURL).pathname)
    }
    const password = page.getByLabel('Password', { exact: true })
    await expect(password).toBeHidden()
    await page.getByText('Sign in with a password', { exact: true }).click()
    const submit = page.getByRole('button', { name: 'Sign in', exact: true })
    await page.getByLabel('Username').fill(owner.username)
    await password.fill('wrong-password')
    await submit.click()
    await expect(page.getByRole('alert')).toHaveText('Incorrect username or password.')
    await expect(password).toBeVisible()

    await page.getByLabel('Username').fill(owner.username)
    await password.fill(owner.password)
    await submit.click()
    await page.goto('auth/')
    await page.getByRole('button', { name: 'Sign out' }).click()
    await expect(page.getByRole('link', { name: 'Sign in with Google' })).toBeVisible()
    await expect(password).toBeHidden()
    expect((await page.request.get('api/database.json')).status()).toBe(401)
  })

  test('a forwarded loopback address does not open a deny-all gallery', async () => {
    const context = await anonymous({ 'X-Forwarded-For': '127.0.0.1' })

    for (const path of ['api/database.json', 'api/events.json']) {
      const response = await context.get(path)
      expect(response.status(), path).toBe(401)
    }
    await context.dispose()
  })

  test('a wrong password is refused', async () => {
    const context = await asUser({ username: owner.username, password: 'not-the-password' })
    const response = await context.get('api/database.json')

    expect(response.status()).toBe(401)
    await context.dispose()
  })

  test('both configured users can read the database', async () => {
    for (const user of [owner, agent]) {
      const context = await asUser(user)
      const response = await context.get('api/database.json')

      expect(response.status(), user.username).toBe(200)
      expect((await response.json()).data.length, user.username).toBeGreaterThan(0)
      await context.dispose()
    }
  })

  test('files are behind the gate', async () => {
    const authed = await asUser(owner)
    const database = await (await authed.get('api/database.json')).json()
    const preview = database.data[0].previews[0]
    await authed.dispose()

    const context = await anonymous()
    expect((await context.get(`files/${preview}`)).status()).toBe(401)
    await context.dispose()

    const again = await asUser(agent)
    expect((await again.get(`files/${preview}`)).status()).toBe(200)
    await again.dispose()
  })

  test('the webapp assets and the probes need no credentials', async () => {
    const context = await anonymous()

    expect((await context.get('favicon.ico')).status()).toBe(200)
    expect((await context.get('health')).status()).toBe(200)
    expect((await context.get('ready')).status()).toBe(200)
    await context.dispose()
  })

  test('a named user receives a search bootstrap without client catalogue state', async ({ browser }) => {
    const context = await browser.newContext({
      baseURL,
    })
    await signIn(context, baseURL, owner)
    const page = await context.newPage()
    await page.goto('photos?q=')

    const state = await page.evaluate(() => window.__homeGallery)
    expect(state.searchPage.items.length).toBeGreaterThan(0)
    expect(state).not.toHaveProperty('entries')
    expect(state).not.toHaveProperty('pluginManager')
    expect(state.disabled).not.toContain('pwa')
    await context.close()
  })
})
