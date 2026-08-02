import assert from 'node:assert/strict'
import { spawnSync } from 'node:child_process'
import test from 'node:test'

import { assertParity } from './compare.mjs'

const parityBinary = process.env.PARITY_BIN
const oracleScript = new URL('./cache_oracle.mjs', import.meta.url).pathname

function runOracle(request) {
  const result = spawnSync(process.execPath, [oracleScript], {
    input: JSON.stringify(request),
    stdio: ['pipe', 'pipe', 'pipe', 'pipe'],
    maxBuffer: 16 * 1024 * 1024,
  })
  if (result.status !== 0) {
    throw new Error(`cache oracle failed: ${result.stderr?.toString()}`)
  }
  return JSON.parse(result.output[3].toString())
}

function runGo(request) {
  const result = spawnSync(parityBinary, ['server.cache'], {
    input: JSON.stringify(request),
    maxBuffer: 16 * 1024 * 1024,
  })
  if (result.status !== 0) {
    throw new Error(`parity binary failed: ${result.stderr.toString()}`)
  }
  return JSON.parse(result.stdout.toString())
}

const cases = [
  {
    label: 'a repeated request is served from the cache',
    requests: [
      { url: '/api/database.json', body: 'first' },
      { url: '/api/database.json', body: 'second' },
    ],
  },
  {
    label: 'a different url is cached separately',
    requests: [
      { url: '/api/database.json', body: 'one' },
      { url: '/api/other.json', body: 'two' },
      { url: '/api/database.json', body: 'ignored' },
    ],
  },
  {
    label: 'each user has its own entry',
    requests: [
      { url: '/api/database.json', username: 'alice', body: 'alice body' },
      { url: '/api/database.json', username: 'bob', body: 'bob body' },
      { url: '/api/database.json', username: 'alice', body: 'ignored' },
    ],
  },
  {
    label: 'anonymous requests share one entry',
    requests: [
      { url: '/api/database.json', body: 'shared' },
      { url: '/api/database.json', body: 'ignored' },
    ],
  },
  {
    label: 'a user entry does not serve anonymous requests',
    requests: [
      { url: '/api/database.json', username: 'alice', body: 'alice body' },
      { url: '/api/database.json', body: 'anonymous body' },
    ],
  },
  {
    // Only a successful response is worth keeping.
    label: 'a failing response is not cached',
    requests: [
      { url: '/api/database.json', status: 404, body: 'missing' },
      { url: '/api/database.json', status: 404, body: 'missing again' },
    ],
  },
  {
    label: 'a clear drops every entry',
    requests: [
      { url: '/api/database.json', body: 'first' },
      { clear: true },
      { url: '/api/database.json', body: 'second' },
    ],
  },
  {
    label: 'a query string is part of the key',
    requests: [
      { url: '/api/database.json?offset=0', body: 'page one' },
      { url: '/api/database.json?offset=10', body: 'page two' },
      { url: '/api/database.json?offset=0', body: 'ignored' },
    ],
  },
]

test('response caching matches the oracle', () => {
  for (const testCase of cases) {
    const request = { duration: 3600, requests: testCase.requests }
    assertParity(`cache ${testCase.label}`, runGo(request), runOracle(request))
  }
})

test('a cached response replaces the handler', () => {
  const request = {
    duration: 3600,
    requests: [
      { url: '/api/database.json', body: 'first' },
      { url: '/api/database.json', body: 'second' },
      { url: '/api/database.json', body: 'third' },
    ],
  }
  const oracle = runOracle(request)
  assert.equal(oracle.handled, 1)
  assert.deepEqual(oracle.bodies, ['first', 'first', 'first'])
  assertParity('cached response', runGo(request), oracle)
})

/** Verifies a one-field perturbation is rejected by the shared comparator. */
test('cache parity comparator has teeth', () => {
  const request = { duration: 3600, requests: [{ url: '/a', body: 'x' }] }
  const expected = runOracle(request)
  const perturbed = { ...expected, handled: 2 }
  assert.throws(
    () => assertParity('perturbed cache', perturbed, expected),
    /perturbed cache parity mismatch/,
  )
})
