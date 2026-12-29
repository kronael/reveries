import { signIn } from '../sign-in.js'
import { execFileSync } from 'node:child_process'
import http from 'node:http'
import https from 'node:https'
import { test, expect } from '@playwright/test'

for (const name of ['AUTH_REVERIES_URL', 'AUTH_REVERIES_USER', 'AUTH_REVERIES_PASSWORD', 'PASSKEY_URL']) {
  if (!process.env[name]) throw new Error(`${name} is required for passkey.spec.js`)
}
const gallery = new URL(process.env.AUTH_REVERIES_URL)
const baseURL = process.env.PASSKEY_URL
const owner = { username: process.env.AUTH_REVERIES_USER, password: process.env.AUTH_REVERIES_PASSWORD }

test.use({ launchOptions: { args: ['--ignore-certificate-errors'] } })

// A browser offers passkeys only on an https page with a host name.
let proxy
test.beforeAll(async () => {
  const made = execFileSync('openssl', ['req', '-x509', '-newkey', 'rsa:2048', '-nodes', '-days', '1',
    '-subj', '/CN=gallery.localhost', '-keyout', '-', '-out', '-'], { encoding: 'utf8', stdio: ['ignore', 'pipe', 'ignore'] })
  proxy = https.createServer({ key: made, cert: made }, (request, answer) => {
    request.pipe(http.request({ host: gallery.hostname, port: gallery.port, path: request.url,
      method: request.method, headers: request.headers }, response => {
      answer.writeHead(response.statusCode, response.headers)
      response.pipe(answer)
    }))
  })
  await new Promise(resolve => proxy.listen(new URL(baseURL).port, '127.0.0.1', resolve))
})
test.afterAll(() => {
  proxy.close()
  proxy.closeAllConnections()
})

async function openBrowser(browser) {
  const context = await browser.newContext({ baseURL, ignoreHTTPSErrors: true })
  const page = await context.newPage()
  const devtools = await context.newCDPSession(page)
  await devtools.send('WebAuthn.enable')
  let phone
  return { context, page, async newPhone() {
    if (phone) await devtools.send('WebAuthn.removeVirtualAuthenticator', { authenticatorId: phone })
    const added = await devtools.send('WebAuthn.addVirtualAuthenticator', { options: {
      protocol: 'ctap2', transport: 'internal', hasResidentKey: true, hasUserVerification: true,
      isUserVerified: true, automaticPresenceSimulation: true } })
    phone = added.authenticatorId
  } }
}

/** A guest joins with a passkey, comes back with it, loses the phone and returns through the admin's link. */
test('an invited person uses a passkey and survives a lost phone', async ({ browser }) => {
  const admin = await openBrowser(browser)
  await signIn(admin.context, baseURL, owner)
  const createInvite = async photos => {
    await admin.page.goto('admin/create-invite')
    await admin.page.getByLabel('Photos the invited person can see').fill(photos)
    await admin.page.getByRole('button', { name: 'Create invite link' }).click()
    return admin.page.getByLabel('Invite link').inputValue()
  }
  const invite = await createInvite('type:video')

  const guest = await openBrowser(browser)
  await guest.newPhone()
  await guest.page.goto(invite)
  await expect(guest.page.getByRole('link', { name: 'I have an account already' })).toBeVisible()
  await expect(guest.page.getByText('This browser cannot make a passkey here.')).toHaveCount(0)
  await guest.page.getByLabel('Your name').fill('Anna')
  await guest.page.getByRole('button', { name: 'Create a passkey' }).click()
  await expect(guest.page).toHaveURL(`${baseURL}photos`)
  await guest.page.goto('auth/')
  await expect(guest.page.getByRole('heading', { name: 'Account' })).toBeVisible()
  await expect(guest.page.getByText('Passkey sign-in: on')).toBeVisible()
  await guest.page.getByRole('button', { name: 'Add a passkey' }).click()
  await expect(guest.page.getByText('This device already has your passkey.')).toBeVisible()

  await guest.page.goto(invite)
  await expect(guest.page).toHaveURL(`${baseURL}photos?q=type%3Avideo`)
  await guest.page.goto('auth/')
  await guest.page.getByRole('button', { name: 'Sign out' }).click()

  const more = await createInvite('type:image')
  await guest.page.goto(more)
  await guest.page.getByRole('link', { name: 'I have an account already' }).click()
  await guest.page.getByRole('button', { name: 'Sign in with a passkey' }).click()
  await expect(guest.page.getByText('You are signed in as Anna.')).toBeVisible()
  await guest.page.getByRole('button', { name: 'Add to my account' }).click()
  await expect(guest.page).toHaveURL(`${baseURL}photos?q=type%3Aimage`)
  await expect(guest.page.getByRole('button', { name: 'Actions' })).toBeVisible()
  await guest.page.goto('auth/')
  await guest.page.getByRole('button', { name: 'Sign out' }).click()
  await guest.page.goto('photos?q=')
  await guest.page.getByRole('button', { name: 'Sign in with a passkey' }).click()
  await expect(guest.page.getByRole('button', { name: 'Actions' })).toBeVisible()
  expect(guest.page.url()).toBe(`${baseURL}photos?q=`)

  await guest.context.clearCookies()
  await guest.newPhone()
  await admin.page.goto('admin/')
  await admin.page.getByRole('link', { name: /Anna/ }).click()
  await admin.page.getByRole('button', { name: /^Create sign-in link/ }).click()
  await guest.page.goto(await admin.page.getByLabel('Sign-in link').inputValue())
  await expect(guest.page.getByRole('heading', { name: 'Welcome back' })).toBeVisible()
  await guest.page.getByRole('button', { name: 'Create a passkey' }).click()
  await expect(guest.page).toHaveURL(`${baseURL}photos`)
  await guest.page.goto('auth/')
  await expect(guest.page.getByText('Anna', { exact: true })).toBeVisible()
  await guest.context.close()
  await admin.context.close()
})
