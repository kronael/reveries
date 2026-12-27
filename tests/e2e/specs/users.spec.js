import { signIn } from '../sign-in.js'
import { randomUUID } from 'node:crypto'
import { readFileSync } from 'node:fs'
import { test, expect } from '@playwright/test'

for (const name of [
  'AUTH_REVERIES_URL', 'AUTH_REVERIES_USER', 'AUTH_REVERIES_PASSWORD',
  'AUTH_AGENT_USER', 'AUTH_AGENT_PASSWORD',
]) {
  if (!process.env[name]) throw new Error(`${name} is required for users.spec.js`)
}
if (process.env.LOCAL_MUTATIONS !== '1') {
  throw new Error('LOCAL_MUTATIONS=1 is required for a disposable local gallery')
}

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

test.describe('personal tags in a gallery with users', () => {
  /**
   * An agent's tag stays out of the owner's suggestions until the owner
   * follows the agent in Users; the photo's Tag panel shows Add to my tags.
   */
  test('personal tags appear after following their owner', async ({ browser }) => {
    const ownerContext = await browser.newContext({ baseURL })
    await signIn(ownerContext, baseURL, owner)
    const agentContext = await browser.newContext({ baseURL })
    await signIn(agentContext, baseURL, agent)
    const database = await ownerContext.request.get('api/database.json')
    expect(database.status()).toBe(200)
    const entry = (await database.json()).data[0]
    const page = await ownerContext.newPage()

    function changeTag(request, action, value) {
      return request.post('api/events', { data: {
        type: 'userAction', id: randomUUID(), targetIds: [entry.id],
        actions: [{ action, value }],
      } })
    }

    async function tags() {
      const response = await ownerContext.request.get('api/suggest.json')
      expect(response.status()).toBe(200)
      return (await response.json()).tags.map(tag => tag.name)
    }

    try {
      const added = await changeTag(agentContext.request,
        'addTag', '@agent/fishing')
      expect(added.status()).toBe(201)
      expect(await tags()).not.toContain('@agent/fishing')

      const projected = await ownerContext.request.get('api/database.json')
      expect(projected.status()).toBe(200)
      expect((await projected.json()).data.find(item => item.id === entry.id)
        .tags).toContain('@agent/fishing')
      const refused = await changeTag(ownerContext.request,
        'addTag', '@agent/x')
      expect(refused.status()).toBe(403)

      await page.goto('browse/users')
      const heading = page.locator('.rail-heading').filter({
        has: page.getByRole('heading', { name: 'agent', exact: true }),
      })
      await expect(heading).toBeVisible()
      await expect(page.getByLabel('agent groups', { exact: true })
        .getByRole('link', { name: /^fishing\b/ })).toBeVisible()
      const follow = heading.getByRole('checkbox', {
        name: "Show tags for agent", exact: true,
      })
      await expect(follow).not.toBeChecked()
      const followed = page.waitForResponse(response =>
        response.request().method() === 'POST' &&
        response.url().endsWith('/auth/follow'))
      await follow.check()
      expect((await followed).status()).toBe(204)
      await expect.poll(tags).toContain('@agent/fishing')

      await page.goto('browse/albums')
      await expect(page.getByRole('link', { name: /^fishing\b/ }))
        .toBeVisible()

      const agentPage = await agentContext.newPage()
      await agentPage.goto(`view/${entry.id}`)
      await agentPage.getByRole('button', { name: 'Edit tags', exact: true })
        .click()
      await expect(agentPage.getByRole('checkbox', { name: 'Add to my tags' }))
        .toBeVisible()

      await page.goto('browse/users')
      const unfollowed = page.waitForResponse(response =>
        response.request().method() === 'POST' &&
        response.url().endsWith('/auth/follow'))
      await follow.uncheck()
      expect((await unfollowed).status()).toBe(204)
      await expect(follow).not.toBeChecked()
      await expect.poll(tags).not.toContain('@agent/fishing')
    } finally {
      try {
        const unfollowed = await ownerContext.request.post('auth/follow', {
          form: { user: 'agent', show: '' },
        })
        expect(unfollowed.status()).toBe(204)
        const removed = await changeTag(agentContext.request,
          'removeTag', '@agent/fishing')
        expect(removed.status()).toBe(201)
      } finally {
        await ownerContext.close()
        await agentContext.close()
      }
    }
  })
})

test.describe('comments in a gallery with users', () => {
  /** A signed-in user's comment shows in Details under their name, survives a reload and goes on removal. */
  test('a comment saves, survives reload and is removed by its author', async ({ browser }) => {
    const context = await browser.newContext({ baseURL })
    await signIn(context, baseURL, owner)
    const page = await context.newPage()
    const text = `comment-${randomUUID()}`
    try {
      const database = await context.request.get('api/database.json')
      const entry = (await database.json()).data[0]
      await page.goto(`view/${entry.id}`)
      await page.getByRole('button', { name: /^Details/ }).click()
      await page.getByRole('textbox', { name: 'Add a comment' }).fill(text)
      const saved = page.waitForResponse(response =>
        response.request().method() === 'POST' && response.url().endsWith('/api/events'))
      await page.getByRole('button', { name: 'Post', exact: true }).click()
      expect((await saved).status()).toBe(201)
      await expect(page.getByText(text)).toBeVisible()
      await page.reload()
      await page.getByRole('button', { name: /^Details/ }).click()
      const comment = page.getByRole('article').filter({ hasText: text })
      await expect(comment.getByRole('button', { name: 'Delete' })).toBeVisible()
      const removed = page.waitForResponse(response =>
        response.request().method() === 'POST' && response.url().endsWith('/api/events'))
      page.once('dialog', dialog => dialog.accept())
      await comment.getByRole('button', { name: 'Delete' }).click()
      expect((await removed).status()).toBe(201)
      await expect(page.getByText(text)).toHaveCount(0)
    } finally {
      await context.close()
    }
  })
})

/** The panel's password reaches the archive: its first member is encrypted, and no archive comes without one. */
test('a list downloads as a ZIP locked with the password on screen', async ({ browser }) => {
  const context = await browser.newContext({ baseURL })
  await signIn(context, baseURL, owner)
  const page = await context.newPage()
  try {
    await page.goto('photos?q=')
    await page.getByRole('button', { name: 'Actions', exact: true }).click()
    await page.getByRole('button', { name: 'Download as ZIP' }).click()
    await expect(page.getByRole('textbox', { name: 'Password' })).toHaveValue(/^[a-z]{6}[-+!?][2-9]{2}$/)
    const started = page.waitForEvent('download')
    await page.getByRole('button', { name: 'Download', exact: true }).click()
    const download = await started
    expect(download.suggestedFilename()).toBe('All photos.zip')
    const archive = readFileSync(await download.path())
    expect(archive.readUInt32LE(0)).toBe(0x04034b50)
    expect(archive.readUInt16LE(6) & 1).toBe(1)
    const unlocked = await context.request.post('api/zip', { form: { q: '' } })
    expect(unlocked.status()).toBe(400)
  } finally {
    await context.close()
  }
})

/** A named link opens one photo in a browser without an account, and Stop sharing ends it. */
test('a signed-in user shares one photo by a named public link', async ({ browser }) => {
  const context = await browser.newContext({ baseURL })
  await signIn(context, baseURL, owner)
  const page = await context.newPage()
  const guestContext = await browser.newContext({ baseURL })
  const guest = await guestContext.newPage()
  let name
  try {
    const entry = (await (await context.request.get('api/database.json')).json()).data
      .find(item => item.type === 'image')
    await page.goto(`view/${entry.id}`)
    await page.getByRole('button', { name: 'Share', exact: true }).click()
    await page.getByRole('button', { name: 'Create link' }).click()
    const field = page.getByRole('textbox', { name: 'Last part of the link' })
    const random = await field.inputValue()
    expect(random).toMatch(/^[A-Z2-7]{26}$/)
    await expect(page.getByRole('radio', { name: 'For ever' })).toBeChecked()
    await field.fill('Summer lake')
    await field.press('Enter')
    await expect(field).toHaveValue('summer-lake')
    const ending = await page.getByText(/^-[a-z2-7]{8}$/).textContent()
    name = 'summer-lake' + ending
    expect((await guest.goto(`s/${random}`)).status()).toBe(404)
    await page.getByText('30 days').click()
    await expect(page.getByText(/^Works until \d/)).toBeVisible()
    expect((await guest.goto(`s/${name}`)).status()).toBe(200)
    await guest.getByRole('img', { name: 'Shared photo' }).evaluate(image => image.decode())
    expect((await guestContext.request.get(`api/entry/${entry.id}`)).status()).not.toBe(200)
    page.once('dialog', dialog => dialog.accept())
    await page.getByRole('button', { name: 'Stop sharing' }).click()
    await expect(page.getByRole('button', { name: 'Create link' })).toBeVisible()
    expect((await guest.goto(`s/${name}`)).status()).toBe(404)
  } finally {
    if (name) await context.request.delete(`api/links/${name}`)
    await guestContext.close()
    await context.close()
  }
})

test('a signed-in user can merge two People cards and undo after reload', async ({ browser }) => {
  const context = await browser.newContext({ baseURL })
  await signIn(context, baseURL, owner)
  const page = await context.newPage()
  const names = ['First portrait group', 'Second portrait group']
  const rows = (await (await context.request.get('api/database.json')).json()).data
  async function tag(index, action) {
    return context.request.post('api/events', { data: {
      type: 'userAction', id: randomUUID(), targetIds: [rows[index].id],
      actions: [{ action, value: 'person/' + names[index] }],
    } })
  }
  try {
    for (const index of names.keys()) expect((await tag(index, 'addTag')).status()).toBe(201)
    await page.goto('browse/people')
    await page.getByRole('button', { name: 'Merge people', exact: true }).click()
    for (const name of names) await page.getByRole('button', { name: new RegExp(name) }).click()
    await page.getByRole('button', { name: 'Merge', exact: true }).click()
    const second = page.getByRole('link', { name: /Second portrait group/ })
    await expect(second).toHaveCount(0)
    await page.reload()
    await page.getByRole('link', { name: /First portrait group/ }).click()
    await expect(second).toHaveCount(0)
    await page.getByRole('button', { name: 'Actions', exact: true }).click()
    await page.getByRole('button', { name: 'Undo merge', exact: true }).click()
    for (const name of names) await expect(page.getByRole('link', { name: new RegExp(name) })).toBeVisible()
  } finally {
    for (const index of names.keys()) await tag(index, 'removeTag')
    await context.close()
  }
})
