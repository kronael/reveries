import { test, expect } from '@playwright/test'

const database = async (request, suffix = '') => {
  const response = await request.get(`api/database.json${suffix}`)
  expect(response.status()).toBe(200)
  expect(response.headers()['content-type']).toContain('application/json')
  return response.json()
}

const ids = [
  'e268dbb03b404267f39cec9de368d0d5700e8075',
  '403eb372e8727ba9a6b3509f54721a20a900dea6',
  '4fe24e1a255936f2c307194bd57e5f6a38cacda3',
  'ccc9180113ee2806b402f174ed7bdd43ab6c9f54',
  '1effd5b35d539e47090dfe3a81dd17e70556a00d',
  'a9b866ad8d32b8b70e7eeb9786f9e3d3664505b6',
  '3520be683f79f729faa1d19877d064b35d2bbce7',
  '6784274f53a6c8e20461ea2077cddda4dae3e916',
  '3964ab8c263d588aa4860517443900eb21908686',
  'e55e5daf1533c6fd4665b00d3a440ae1753d9e92',
  'a10ca430972669924a8b49ae320ade6f69b2ac62',
  'df73799ef9ceed8d439c63ab3c21e68c6a6c77ef',
  'c02a0f664edc54a795e0a077525c5b978d703e5e',
  'e0d3f29e3a46b99eb0bf9370fb23137067470512',
  'ed97908852c9ee7a49f7ead37c328e2279d55a6a',
  '802078a8f2b262f73493a4be0336583b0e18c9ee',
]

const expectIds = (result, expected) => {
  expect(result.data.map(entry => entry.id)).toEqual(expected)
}

test.describe('independent server contracts', () => {
  test('the full database carries its declared wire type and entries', async ({ request }) => {
    const result = await database(request)
    expect(result.type).toBe('home-gallery/database@1.3.0')
    expect(result.created).toBe('2026-08-05T21:06:19.193Z')
    expectIds(result, ids)
  })

  test('a limit below ten uses the contract minimum', async ({ request }) => {
    const limited = await database(request, '?limit=5')
    expect(limited.limit).toBe(10)
    expectIds(limited, ids.slice(0, 10))
  })

  test('an offset selects the same entries as an independent slice', async ({ request }) => {
    const limited = await database(request, '?limit=5&offset=2')
    expect(limited.offset).toBe(2)
    expectIds(limited, ids.slice(2, 12))
  })

  test('an explicit zero offset preserves the complete first page', async ({ request }) => {
    const offset = await database(request, '?offset=0')
    expect(offset.offset).toBe(0)
    expectIds(offset, ids)
  })

  test('a large limit is capped by the available entries', async ({ request }) => {
    const limited = await database(request, '?limit=100')
    expect(limited.limit).toBe(16)
    expectIds(limited, ids)
  })

  test('an invalid limit falls back to the complete database', async ({ request }) => {
    const invalid = await database(request, '?limit=abc')
    expectIds(invalid, ids)
  })

  test('a declared preview is a nonempty image response', async ({ request }) => {
    const preview = 'e2/68/dbb03b404267f39cec9de368d0d5700e8075-image-preview-128.jpg'
    const response = await request.get(`files/${preview}`)
    expect(response.status()).toBe(200)
    expect(response.headers()['content-type']).toMatch(/^image\//)
    expect((await response.body()).length).toBeGreaterThan(100)
  })
})
