import assert from 'node:assert/strict'
import { spawnSync } from 'node:child_process'
import test from 'node:test'

import { assertParity } from './compare.mjs'

const parityBinary = process.env.PARITY_BIN
const oracleScript = new URL('./query_context_oracle.mjs', import.meta.url).pathname

function runOracle(request) {
  const result = spawnSync(process.execPath, [oracleScript], {
    input: JSON.stringify(request),
    stdio: ['pipe', 'pipe', 'pipe', 'pipe'],
    maxBuffer: 16 * 1024 * 1024,
  })
  if (result.status !== 0) {
    throw new Error(`query context oracle failed: ${result.stderr?.toString()}`)
  }
  return JSON.parse(result.output[3].toString())
}

function runGo(request) {
  const result = spawnSync(parityBinary, ['server.query-context'], {
    input: JSON.stringify(request),
    maxBuffer: 16 * 1024 * 1024,
  })
  if (result.status !== 0) {
    throw new Error(`parity binary failed: ${result.stderr.toString()}`)
  }
  return JSON.parse(result.stdout.toString())
}

const requests = [
  // A query without a request behind it reports none.
  { label: 'no request', method: '' },
  { label: 'a plain request', method: 'GET', remoteAddress: '10.0.0.1' },
  {
    label: 'a proxied request',
    method: 'GET',
    forwardedFor: '203.0.113.5',
    remoteAddress: '10.0.0.1',
  },
  { label: 'only a forwarded address', method: 'GET', forwardedFor: '203.0.113.5' },
  { label: 'no address at all', method: 'GET' },
  { label: 'a named user', method: 'GET', remoteAddress: '10.0.0.1', username: 'alice' },
  { label: 'an authorised request', method: 'GET', ignoreAuth: true },
  { label: 'an unauthorised request', method: 'GET', ignoreAuth: false },
  { label: 'a post request', method: 'POST', remoteAddress: '10.0.0.1' },
]

test('the query context request matches the oracle', () => {
  const request = { requests }
  const oracle = runOracle(request)
  const go = runGo(request)
  for (const [index, entry] of requests.entries()) {
    assertParity(`query context ${entry.label}`, go.requests[index], oracle.requests[index])
  }
})

test('a request without a method reports no plugin request', () => {
  const oracle = runOracle({ requests: [{ method: '' }] })
  assert.equal(oracle.requests[0], false)
  assertParity('no request', runGo({ requests: [{ method: '' }] }), oracle)
})

test('a forwarded address wins over the socket address', () => {
  const request = {
    requests: [{ method: 'GET', forwardedFor: '203.0.113.5', remoteAddress: '10.0.0.1' }],
  }
  const oracle = runOracle(request)
  assert.equal(oracle.requests[0].remoteAddress, '203.0.113.5')
  assert.equal(oracle.requests[0].username, 'anonymous')
  assertParity('forwarded address', runGo(request), oracle)
})

/** Verifies a one-field perturbation is rejected by the shared comparator. */
test('query context parity comparator has teeth', () => {
  const request = { requests: [{ method: 'GET', remoteAddress: '10.0.0.1' }] }
  const expected = runOracle(request)
  const perturbed = structuredClone(expected)
  perturbed.requests[0].username = 'alice'
  assert.throws(
    () => assertParity('perturbed context', perturbed, expected),
    /perturbed context parity mismatch/,
  )
})
