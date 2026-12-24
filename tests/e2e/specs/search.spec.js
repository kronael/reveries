import { test, expect, request as playwrightRequest } from '@playwright/test'

/**
 * Queries on the database route, the per-user filter, and the share pages.
 *
 * The fixture gallery holds sixteen photos; one shows a dog (the retriever)
 * and some show a boat. A comparison nothing serves is a 400 on the Go server,
 * where a typo or a service that is down must not look like a library that
 * matches everything.
 */

const query = async (request, q) => request.get(`api/database.json?q=${encodeURIComponent(q)}`)

const stateOf = html => {
  const match = html.match(/<script id="gallery" type="application\/json">(.*?)<\/script>/s)
  expect(match, 'the page carries its state').toBeTruthy()
  return JSON.parse(match[1])
}

const hasObject = (entry, name) => (entry.objects || []).some(object => object.class == name)

test('a class query selects the entries that show it', async ({ request }) => {
  const response = await query(request, 'object:dog')
  expect(response.status()).toBe(200)
  const { data } = await response.json()

  expect(data.length).toBeGreaterThan(0)
  expect(data.every(entry => hasObject(entry, 'dog'))).toBe(true)
  expect(data.map(entry => entry.files[0].filename)).toContain('golden-retriever.jpg')
})

test('a bare word is matched against the text of the entry', async ({ request }) => {
  const { data } = await (await query(request, 'dog')).json()
  expect(data.map(entry => entry.files[0].filename)).toContain('golden-retriever.jpg')
})

test('an order clause orders the result', async ({ request }) => {
  const { data } = await (await query(request, 'order by width asc')).json()
  const widths = data.map(entry => entry.width)

  expect(widths.length).toBeGreaterThan(1)
  expect(widths).toEqual([...widths].sort((a, b) => a - b))
})

test('a comparison nothing serves is refused', async ({ request }) => {
  for (const [q, message] of [
    ['bogus:dog', 'Unknown cmp mapping. key=bogus, op=:'],
    ['year:abc', 'Unknown cmp mapping. key=year, op=='],
  ]) {
    const response = await query(request, q)
    expect(response.status(), q).toBe(400)
    const body = await response.json()
    expect(body.error.code).toBe(400)
    expect(body.error.message).toBe(
      `Failed to filter database with query '${q}': Error: ${message}`,
    )
  }
})

test('a query that does not parse is refused', async ({ request }) => {
  const response = await query(request, '(')
  expect(response.status()).toBe(400)
  expect((await response.json()).error.message).toMatch(
    /^Failed to filter database with query '\(': Error: Failed to parse query '\(': Error: /,
  )
})

test('a repeated q is refused', async ({ request }) => {
  const response = await request.get('api/database.json?q=a&q=b')
  expect(response.status()).toBe(400)
  expect((await response.json()).error.message).toBe(
    "Failed to filter database with query 'a,b': Error: " +
      "Failed to parse query 'a,b': TypeError: text?.trim is not a function",
  )
})

test('a page of a query is floored at ten or the number of matches', async ({ request }) => {
  const whole = await (await query(request, 'boat')).json()
  const paged = await (await request.get('api/database.json?q=boat&limit=1')).json()

  expect(whole.data.length).toBeGreaterThan(0)
  expect(paged.limit).toBe(Math.min(10, whole.data.length))
  expect(paged.data.length).toBe(Math.min(10, whole.data.length))
})

test('a view page carries its window and meta tags, an old share address opens it', async ({
  request,
}) => {
  const { data } = await (await request.get('api/database.json')).json()
  const id = data[0].id.slice(0, 7)

  const view = await (await request.get(`view/${id}`)).text()
  expect(stateOf(view).searchPage.items.map(entry => entry.id)).toContain(data[0].id)
  expect(view).toContain('<meta property="og:title" content="')

  const share = await (await request.get(`share/${id}`)).text()
  expect(stateOf(share).searchPage.items.map(entry => entry.id)).toContain(data[0].id)

  const missing = await (await request.get('view/zzzzzz')).text()
  expect(stateOf(missing).searchPage.items).toEqual([])
  expect(missing).not.toContain('og:title')
})

const expectML = process.env.EXPECT_ML === '1'

const unavailable = {
  error: { code: 'ml_api_unavailable', message: 'ML API is unavailable' },
}

test.describe('semantic search', () => {
  const embed = (request, text) => request.post('text-embed', { data: { text } })

  const embedOrUnavailable = async request => {
    const response = await embed(request, 'a dog')
    const unreachable = response.status() == 502
    if (unreachable && !expectML) {
      expect(await response.json()).toEqual(unavailable)
      return undefined
    }
    expect(response.status(), 'text-embed with the service expected').toBe(200)
    return response
  }

  const firstFilename = async (request, q) => {
    const { data } = await (await query(request, q)).json()
    return { count: data.length, first: data[0]?.files[0].filename }
  }

  test('text-embed answers an embedding, or says the service is unreachable', async ({ request }) => {
    const response = await embed(request, 'a dog')
    if (response.status() == 502) {
      expect(await response.json()).toEqual(unavailable)
      expect(expectML, 'EXPECT_ML=1 needs the inference service').toBe(false)
      return
    }
    expect(response.status()).toBe(200)
    const body = await response.json()
    expect(body.model).toBe('siglip')
    expect(typeof body.version).toBe('string')
    expect(body.data.length).toBeGreaterThan(0)
    expect(body.data.every(value => typeof value == 'number')).toBe(true)
  })

  test('a semantic term either runs or reports an unavailable service', async ({ request }) => {
    const response = await embed(request, 'a dog')
    if (response.status() != 502) {
      expect(response.status()).toBe(200)
      expect((await query(request, 'semantic:dog')).status()).toBe(200)
      return
    }

    const failed = await query(request, 'semantic:dog')
    expect(failed.status()).toBe(400)
    expect((await failed.json()).error.message).toBe(
      "Failed to filter database with query 'semantic:dog': Error: Failed to prepare query",
    )
    expect((await query(request, 'dog')).status(), 'free text needs no service').toBe(200)
  })

  test('the entry a text names comes first', async ({ request }) => {
    const response = await embedOrUnavailable(request)
    if (!response) return

    const dog = await firstFilename(request, 'semantic:dog')
    expect(dog.first).toBe('golden-retriever.jpg')

    const skyline = await firstFilename(request, 'semantic:"a city skyline at night"')
    console.log(`semantic:"a city skyline at night": ${skyline.count} entries`)
    expect(skyline.first).toBe('city-night.jpg')
  })
})

const authURL = process.env.AUTH_REVERIES_URL
const authBase = authURL && (authURL.endsWith('/') ? authURL : `${authURL}/`)

test.describe('a user with a filter', () => {
  test.skip(!authURL, 'AUTH_REVERIES_URL is not set')

  const as = ({ username, password }) =>
    playwrightRequest.newContext({
      baseURL: authBase,
      httpCredentials: { username, password, send: 'always' },
    })
  const owner = {
    username: process.env.AUTH_REVERIES_USER,
    password: process.env.AUTH_REVERIES_PASSWORD,
  }
  const agent = {
    username: process.env.AUTH_AGENT_USER,
    password: process.env.AUTH_AGENT_PASSWORD,
  }

  test('never sees what the filter excludes', async () => {
    const owned = await as(owner)
    const everything = await (await owned.get('api/database.json')).json()
    const boats = await (await query(owned, 'object:boat')).json()
    expect(everything.data).toHaveLength(16)
    expect(boats.data.length).toBeGreaterThan(0)

    const agented = await as(agent)
    const seen = await (await agented.get('api/database.json')).json()
    expect(seen.data.length).toBeGreaterThan(0)
    expect(seen.data.length).toBeLessThan(16)
    expect(seen.data.some(entry => hasObject(entry, 'boat'))).toBe(false)

    for (const q of ['object:boat', 'boat', 'object:boat or dog']) {
      const found = await (await query(agented, q)).json()
      expect(found.data.some(entry => hasObject(entry, 'boat')), q).toBe(false)
    }
    expect((await (await query(agented, 'object:boat')).json()).data).toEqual([])

    const page = stateOf(await (await agented.get('')).text())
    expect(page.searchPage.items.length).toBeGreaterThan(0)
    expect(page.searchPage.items.some(entry => boats.data.some(boat => boat.id === entry.id))).toBe(false)
    expect(stateOf(await (await owned.get('')).text()).searchPage.items).toHaveLength(16)

    const hidden = boats.data[0].id.slice(0, 7)
    const view = await (await agented.get(`view/${hidden}`)).text()
    expect(stateOf(view).searchPage.items).toEqual([])
    expect(view).not.toContain('og:title')

    await owned.dispose()
    await agented.dispose()
  })
})
