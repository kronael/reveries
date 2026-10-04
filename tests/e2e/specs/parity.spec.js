import { test, expect } from '@playwright/test'

/**
 * Differential checks between the Go server and the TypeScript one.
 *
 * Both must be serving the same data directory. Set PARITY_URL to the second
 * server; without it these are skipped rather than silently passing.
 */

const parityURL = process.env.PARITY_URL?.replace(/\/?$/, '/')

test.describe('server parity', () => {
  test.skip(!parityURL, 'PARITY_URL names the server to compare against')

  const routes = [
    'api/database.json',
    'api/database.json?limit=5',
    'api/database.json?limit=5&offset=2',
    'api/database.json?offset=0',
    'api/database.json?limit=100',
    'api/database.json?limit=abc',
  ]

  for (const route of routes) {
    test(`${route} is byte-identical`, async ({ request, playwright }) => {
      const other = await playwright.request.newContext({ baseURL: parityURL })
      try {
        const [mine, theirs] = await Promise.all([
          request.get(route),
          other.get(route),
        ])
        expect(mine.status()).toBe(theirs.status())
        expect(Buffer.compare(await mine.body(), await theirs.body()),
          `${route} differs`).toBe(0)
      } finally {
        await other.dispose()
      }
    })
  }

  test('previews are byte-identical', async ({ request, playwright }) => {
    const other = await playwright.request.newContext({ baseURL: parityURL })
    try {
      const database = await (await request.get('api/database.json')).json()
      for (const entry of database.data.slice(0, 5)) {
        const preview = entry.previews[0]
        if (!preview) continue
        const [mine, theirs] = await Promise.all([
          request.get(`files/${preview}`),
          other.get(`files/${preview}`),
        ])
        expect(Buffer.compare(await mine.body(), await theirs.body()),
          `preview ${preview} differs`).toBe(0)
      }
    } finally {
      await other.dispose()
    }
  })
})
