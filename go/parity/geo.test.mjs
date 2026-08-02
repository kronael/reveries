import assert from 'node:assert/strict'
import { spawnSync } from 'node:child_process'
import test from 'node:test'

import { assertParity } from './compare.mjs'

const parityBinary = process.env.PARITY_BIN
const oracleScript = new URL('./geo_oracle.mjs', import.meta.url).pathname

function runOracle(request) {
  const result = spawnSync(process.execPath, [oracleScript], {
    input: JSON.stringify(request),
    stdio: ['pipe', 'pipe', 'pipe', 'pipe'],
    maxBuffer: 64 * 1024 * 1024,
  })
  if (result.status !== 0) {
    throw new Error(`geo oracle failed: ${result.stderr?.toString()}`)
  }
  return JSON.parse(result.output[3].toString())
}

function runGo(request) {
  const result = spawnSync(parityBinary, ['extractor.geo'], {
    input: JSON.stringify(request),
    maxBuffer: 64 * 1024 * 1024,
  })
  if (result.status !== 0) {
    throw new Error(`parity binary failed: ${result.stderr.toString()}`)
  }
  return JSON.parse(result.stdout.toString())
}

const entry = (name, gpsPosition, files = []) => ({
  sha1sum: name.repeat(40).slice(0, 40),
  indexName: 'files',
  filename: `${name}.jpg`,
  files,
  gpsPosition,
})

const address = {
  osm_type: 'way',
  address: { city: 'Munich', country: 'Germany', country_code: 'de' },
}
const ok = { status: 200, body: JSON.stringify(address) }

const scenarios = [
  { label: 'a position is looked up and stored', entries: [entry('a', '48.1234567 11.5')], responses: [ok] },
  { label: 'a negative position', entries: [entry('b', '-33.8688 151.2093')], responses: [ok] },
  { label: 'exponent notation is accepted', entries: [entry('c', '4.8e1 1.15e1')], responses: [ok] },
  { label: 'an entry without a position is skipped', entries: [entry('d', '')], responses: [ok] },
  { label: 'a malformed position is warned about', entries: [entry('e', '48.1, 11.5')], responses: [ok] },
  { label: 'a non numeric position is warned about', entries: [entry('f', 'abc def')], responses: [ok] },
  { label: 'the origin is discarded', entries: [entry('g', '0 0')], responses: [ok] },
  { label: 'a position under a thousandth is discarded', entries: [entry('h', '0.0001 0.0002')], responses: [ok] },
  {
    label: 'an already stored lookup is skipped',
    entries: [entry('i', '48.1 11.5', ['geo-reverse.json'])],
    responses: [ok],
  },
  {
    label: 'a server error is warned about',
    entries: [entry('j', '48.1 11.5')],
    responses: [{ status: 500, body: 'boom\nsecond line' }],
  },
  {
    label: 'a rate limit stops every later lookup',
    entries: [entry('k', '48.1 11.5'), entry('l', '49.1 12.5')],
    responses: [{ status: 429, body: 'slow down' }, ok],
  },
  {
    label: 'an unparsable body is warned about',
    entries: [entry('m', '48.1 11.5')],
    responses: [{ status: 200, body: 'not json' }],
  },
  {
    label: 'a partial address still renders a summary',
    entries: [entry('n', '48.1 11.5')],
    responses: [{ status: 200, body: JSON.stringify({ osm_type: 'node', address: { country: 'Italy' } }) }],
  },
  {
    label: 'an address without fields renders undefined',
    entries: [entry('o', '48.1 11.5')],
    responses: [{ status: 200, body: '{}' }],
  },
  {
    label: 'a 204 counts as successful',
    entries: [entry('p', '48.1 11.5')],
    responses: [{ status: 204, body: '' }],
  },
  {
    label: 'several entries are looked up in order',
    entries: [entry('q', '48.1 11.5'), entry('r', ''), entry('s', '49.1 12.5')],
    responses: [ok, ok],
  },
]

test('geo reverse scenarios match the oracle', () => {
  for (const scenario of scenarios) {
    const request = { entries: scenario.entries, responses: scenario.responses }
    assertParity(`geo ${scenario.label}`, runGo(request), runOracle(request))
  }
})

test('the accept language header matches the oracle', () => {
  const languages = [
    undefined,
    ['en'],
    ['en', 'de'],
    ['de', 'en', 'fr'],
    ['a', 'b', 'c', 'd', 'e'],
  ]
  for (const addressLanguage of languages) {
    const request = {
      entries: [entry('a', '48.1 11.5')],
      responses: [ok],
      ...(addressLanguage ? { addressLanguage } : {}),
    }
    const oracle = runOracle(request)
    assertParity(`accept language ${addressLanguage}`, runGo(request), oracle)
  }
})

test('the default languages produce the documented header', () => {
  const request = { entries: [entry('a', '48.1234567 11.5')], responses: [ok] }
  const oracle = runOracle(request)
  assert.equal(oracle.requests[0].acceptLanguage, 'en,de;q=0.8,*;q=0.5')
  assert.equal(oracle.requests[0].userAgent, 'home-gallery/1.0.0')
  assert.match(oracle.requests[0].url, /lat=48\.1234567&lon=11\.5000000/)
  assertParity('default header', runGo(request), oracle)
})

/** Verifies a one-field perturbation is rejected by the shared comparator. */
test('geo parity comparator has teeth', () => {
  const request = { entries: [entry('a', '48.1 11.5')], responses: [ok] }
  const expected = runOracle(request)
  const perturbed = structuredClone(expected)
  perturbed.requests[0].acceptLanguage = 'en'
  assert.throws(
    () => assertParity('perturbed geo', perturbed, expected),
    /perturbed geo parity mismatch/,
  )
})
