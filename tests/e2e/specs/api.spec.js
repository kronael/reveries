import { test, expect } from '@playwright/test'

/**
 * The HTTP contract the browser and any other client depend on.
 *
 * These run against whatever is serving, so the same assertions hold for the
 * Go server and the TypeScript one. A difference between them is a parity
 * failure, not a test that needs relaxing.
 */

test('the database route serves a gallery database', async ({ request }) => {
  const response = await request.get('/api/database.json')
  expect(response.status()).toBe(200)
  expect(response.headers()['content-type']).toContain('application/json')

  const database = await response.json()
  expect(database.type).toMatch(/^home-gallery\/database@/)
  expect(Array.isArray(database.data)).toBe(true)
  expect(database.data.length).toBeGreaterThan(0)

  // The header names the type before the entries, which the browser relies on
  // when it streams a large database.
  expect(Object.keys(database)).toContain('created')
})

test('every entry carries what the browser renders it with', async ({ request }) => {
  const database = await (await request.get('/api/database.json')).json()

  for (const entry of database.data) {
    expect(entry.id, 'entry id').toMatch(/^[0-9a-f]{40}$/)
    expect(entry.type, `type of ${entry.id}`).toBeTruthy()
    expect(entry.date, `date of ${entry.id}`).toBeTruthy()
    expect(Array.isArray(entry.files), `files of ${entry.id}`).toBe(true)
    expect(entry.files.length, `files of ${entry.id}`).toBeGreaterThan(0)
    expect(Array.isArray(entry.previews), `previews of ${entry.id}`).toBe(true)
  }
})

test('a page is never smaller than ten entries', async ({ request }) => {
  const all = await (await request.get('/api/database.json')).json()
  const total = all.data.length

  const paged = await (await request.get('/api/database.json?limit=5')).json()
  // The limit is floored at ten, which is the documented behaviour rather
  // than a rounding accident. See BUGS.md RV20.
  expect(paged.limit).toBe(Math.min(10, total))
  expect(paged.data.length).toBe(Math.min(10, total))
  expect(paged.offset).toBe(0)
})

test('an offset selects a later page', async ({ request }) => {
  const all = await (await request.get('/api/database.json')).json()
  if (all.data.length < 3) test.skip(true, 'needs at least three entries')

  const paged = await (await request.get('/api/database.json?offset=2&limit=10')).json()
  expect(paged.offset).toBe(2)
  expect(paged.data[0].id).toBe(all.data[2].id)
})

test('an unparsable limit falls back to the whole database', async ({ request }) => {
  const all = await (await request.get('/api/database.json')).json()
  const paged = await (await request.get('/api/database.json?limit=abc')).json()
  expect(paged.data.length).toBe(all.data.length)
})

test('every preview a database names can be fetched', async ({ request }) => {
  const database = await (await request.get('/api/database.json')).json()

  for (const entry of database.data) {
    for (const preview of entry.previews) {
      const response = await request.get(`/files/${preview}`)
      expect(response.status(), `preview ${preview}`).toBe(200)
      const body = await response.body()
      expect(body.length, `preview ${preview} is not empty`).toBeGreaterThan(0)
    }
  }
})

test('a file outside the storage directory is never disclosed', async ({ request }) => {
  // A traversing path must not escape the storage root. See BUGS.md RV14.
  // The assertion is on the body, not the status: an HTTP client normalises
  // "../.." before the request is sent, so a status check would pass without
  // ever testing the server, and the browser application answers unknown
  // paths with a 200 by design.
  const paths = [
    '/files/../../etc/passwd',
    '/files/..%2f..%2fetc%2fpasswd',
    '/files/%2e%2e%2f%2e%2e%2fetc%2fpasswd',
    '/files/....//....//etc/passwd',
  ]

  for (const path of paths) {
    const response = await request.get(path, { maxRedirects: 0 })
    const body = await response.text()
    expect(body, `${path} disclosed a system file`).not.toContain('root:x:')
    expect(body, `${path} disclosed a shell path`).not.toMatch(/\/bin\/(ba)?sh\b/)
  }
})

test('a missing file is refused rather than served empty', async ({ request }) => {
  const response = await request.get('/files/00/00/does-not-exist.jpg')
  expect(response.status()).toBe(404)
})

test('health and readiness report the server state', async ({ request }) => {
  const health = await request.get('/health')
  expect(health.status()).toBe(200)

  const ready = await request.get('/ready')
  expect(ready.status()).toBe(200)
})
