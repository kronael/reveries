import { randomUUID } from 'node:crypto'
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
   * follows the agent in Users; the photo's Tag panel shows Only for me.
   */
  test('personal tags appear after following their owner', async ({ browser }) => {
    const ownerContext = await browser.newContext({
      baseURL, httpCredentials: { ...owner, send: 'always' },
    })
    const agentContext = await browser.newContext({
      baseURL, httpCredentials: { ...agent, send: 'always' },
    })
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
        name: "Show agent's tags", exact: true,
      })
      await expect(follow).not.toBeChecked()
      const followed = page.waitForResponse(response =>
        response.request().method() === 'POST' &&
        response.url().endsWith('/auth/follow'))
      await follow.check()
      expect((await followed).status()).toBe(204)
      await expect.poll(tags).toContain('@agent/fishing')

      await page.goto('browse/albums')
      await expect(page.getByRole('link', { name: /^@agent\/fishing\b/ }))
        .toBeVisible()

      const agentPage = await agentContext.newPage()
      await agentPage.goto(`view/${entry.id}`)
      await agentPage.getByRole('button', { name: 'Edit tags', exact: true })
        .click()
      await expect(agentPage.getByRole('checkbox', { name: 'Only for me' }))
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
