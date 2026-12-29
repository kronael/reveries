import { signIn } from '../sign-in.js'
import { test, expect, request as playwrightRequest } from '@playwright/test'

const url = process.env.AUTH_REVERIES_URL
const authBase = url && (url.endsWith('/') ? url : `${url}/`)
const owner = {
  username: process.env.AUTH_REVERIES_USER,
  password: process.env.AUTH_REVERIES_PASSWORD,
}

const views = {
  phone: { viewport: { width: 390, height: 844 }, isMobile: true, hasTouch: true },
  desktop: { viewport: { width: 1440, height: 900 } },
}

const pageFits = async page => {
  const widths = await page.evaluate(() => ({
    page: document.documentElement.scrollWidth,
    window: window.innerWidth,
  }))
  expect(widths.page).toBeLessThanOrEqual(widths.window)
}

const smallTargets = (page, selector) => page.locator(selector).evaluateAll(nodes =>
  nodes
    .filter(node => node.checkVisibility())
    .map(node => node.getBoundingClientRect())
    .filter(box => box.width < 48 || box.height < 48)
    .map(box => `${box.width}x${box.height}`))

const controls = 'button, input:not([type=checkbox]):not([type=hidden])'

const press = (locator, device) => (device.hasTouch ? locator.tap() : locator.click())

test.describe('sign-in, admin, account and slideshow', () => {
  test.skip(!url, 'AUTH_REVERIES_URL is not set')

  test.beforeEach(async ({ context }) => {
    await context.route('**/*', route => {
      const { hostname } = new URL(route.request().url())
      return hostname === '127.0.0.1' ? route.continue() : route.abort()
    })
  })

  for (const [view, device] of Object.entries(views)) {
    test.describe(view, () => {
      test.use(device)

      test.describe('without credentials', () => {
        test.use({ baseURL: authBase })

        test('the sign-in page offers the providers and a password', async ({ page }) => {
          await page.goto('auth/sign-in')

          await expect(page.getByRole('heading', { name: 'Sign in' })).toBeVisible()
          for (const name of ['Sign in with Google', 'Continue with Facebook']) {
            await expect(page.getByRole('link', { name })).toBeVisible()
          }
          const option = page.getByText('Sign in with a password', { exact: true })
          const password = page.getByLabel('Password', { exact: true })
          await expect(password).toBeHidden()
          await press(option, device)
          await expect(password).toBeVisible()
          await expect(password).toHaveCSS('border-top-color', 'rgb(190, 187, 178)')
          await pageFits(page)
          expect(await smallTargets(page, '.short-form a, .short-form summary')).toEqual([])
        })

        test('a request without credentials is answered with the sign-in page', async ({ page }) => {
          const response = await page.goto('./')

          expect(response.status()).toBe(200)
          expect(response.headers()['www-authenticate']).toBeUndefined()
          await expect(page.getByText('Sign in with a password', { exact: true })).toBeVisible()
          await expect(page.getByLabel('Password', { exact: true })).toBeHidden()
          await pageFits(page)
        })
      })

      test.describe('as the owner', () => {
        test.use({ baseURL: authBase })
        test.beforeEach(async ({ context }) => signIn(context, authBase, owner))

        test('the admin page adds a user and scrolls its table inside a wrapper', async ({ page }) => {
          const username = `guest-${view}`
          await page.goto('admin/')
          await press(page.getByRole('link', { name: 'Create user' }), device)
          const form = page.locator('form', { has: page.getByRole('button', { name: 'Create user' }) })
          await form.getByLabel('Username').fill(username)
          await form.getByLabel('Photos this user can see').fill('index = source')
          await form.getByLabel('Password').fill('guest-e2e')
          await form.getByRole('button', { name: 'Create user' }).click()

          await expect(page.getByRole('heading', { level: 1, name: username })).toBeVisible()
          await expect(page.getByRole('status')).toHaveText(new RegExp(
            `^User added\\. This user sees [1-9]\\d* (photos?|videos?|items)\\.$`))
          await pageFits(page)
          expect(await smallTargets(page, controls)).toEqual([])
          await page.goto('admin/')
          await expect(page.locator(`#user-${username}`)).toContainText(username)
          await page.goto('admin/access')
          await pageFits(page)
          const wrapper = await page.locator('.scroll').evaluate(node => node.scrollWidth > node.clientWidth)
          if (view === 'phone') expect(wrapper).toBe(true)
        })

        test('the account page saves a name and the viewer sets the picture', async ({ page }) => {
          await page.goto('./')
          await page.getByRole('button', { name: 'Settings' }).click()
          await page.getByRole('link', { name: 'Account' }).click()
          await expect(page.getByRole('heading', { name: 'Account' })).toBeVisible()
          await pageFits(page)
          expect(await smallTargets(page, controls)).toEqual([])
          await expect(page.locator('.account-actions a').first()).toBeVisible()
          expect(await smallTargets(page, '.account-actions a')).toEqual([])
          await page.goto('auth/?pick=1&offset=0')
          await expect(page.locator('.account-actions a').first()).toBeVisible()
          expect(await smallTargets(page, '.account-actions a')).toEqual([])
          await page.goto('auth/')

          await page.getByLabel('Name', { exact: true }).fill(`Owner ${view}`)
          await page.getByRole('button', { name: 'Save name' }).click()
          await expect(page.getByRole('heading', { name: `Owner ${view}` })).toBeVisible()

          await page.goto('photos?q=')
          const photo = page.getByRole('button', { name: /^Open photo\b/ }).first()
          await photo.click()
          await expect(page).toHaveURL(/\/view\/[a-f0-9]+$/)
          const id = new URL(page.url()).pathname.split('/').at(-1)
          await page.getByRole('link', { name: 'Use as my picture' }).click()
          const proposed = page.getByRole('img', { name: 'The photo you chose' })
          await expect(proposed).toHaveAttribute('src', new RegExp(id.slice(0, 2) + "/" + id.slice(2, 4) + "/" + id.slice(4)))
          const picture = await proposed.getAttribute('src')
          await page.getByRole('button', { name: 'Use this picture' }).click()
          await expect(page.getByRole('img', { name: 'Your picture' })).toHaveAttribute('src', picture)

          await page.goto('./')
          const avatar = page.getByRole('button', { name: 'Settings' }).locator('img.avatar')
          await expect(avatar).toBeVisible()
          await expect.poll(() => avatar.evaluate(image => image.naturalWidth)).toBeGreaterThan(0)
        })
      })

      test('the slideshow keeps its bar and answers Pause, Next and Escape', async ({ page }) => {
        await page.goto('./')
        await press(page.getByRole('button', { name: 'Settings' }), device)
        await expect(page.getByRole('group', { name: 'Settings' }).getByRole('link', { name: 'About' })).toBeVisible()
        await expect(page.getByRole('button', { name: 'Shortcuts' })).toBeVisible({ visible: !device.hasTouch })
        await page.keyboard.press('Escape')
        await press(page.getByRole('button', { name: 'Play slideshow' }), device)

        const bar = page.locator('.gallery-bar')
        const slide = page.locator('main.slideshow img').first()
        await expect(slide).toBeVisible()
        await expect(bar).toBeVisible()
        await pageFits(page)
        expect(await smallTargets(page, '.gallery-bar button')).toEqual([])
        await expect(page.getByRole('button', { name: 'Shortcuts' })).toBeVisible({ visible: !device.hasTouch })

        await press(page.getByRole('button', { name: 'Pause' }), device)
        await expect(page.getByRole('button', { name: 'Play', exact: true })).toBeVisible()
        const first = await slide.getAttribute('data-id')
        await press(page.getByRole('button', { name: 'Next' }), device)
        await expect(slide).not.toHaveAttribute('data-id', first)
        await expect(bar).toHaveJSProperty('offsetTop', 0)
        await expect(bar).toBeVisible()

        await press(slide, device)
        await page.keyboard.press('Escape')
        await expect(page.getByRole('button', { name: 'Play slideshow' })).toBeVisible()
      })
    })
  }

  test.describe('a form on another local port', () => {
    test('cannot change a user', async ({ context, page }) => {
      await signIn(context, authBase, owner)
      const target = `${authBase}admin/users`
      await page.goto('health')
      const response = page.waitForResponse(target)
      await page.evaluate(action => {
        const form = document.createElement('form')
        form.method = 'post'
        form.action = action
        form.innerHTML = '<input name="username" value="mallory">'
        document.body.append(form)
        form.submit()
      }, target)

      expect((await response).status()).toBe(403)
      const owned = await playwrightRequest.newContext({
        baseURL: authBase,
        httpCredentials: { ...owner, send: 'always' },
      })
      expect(await (await owned.get('admin/')).text()).not.toContain('mallory')
      await owned.dispose()
    })
  })
})
