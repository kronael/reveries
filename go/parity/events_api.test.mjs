import assert from 'node:assert/strict'
import { spawnSync } from 'node:child_process'
import test from 'node:test'

import { assertParity } from './compare.mjs'

const parityBinary = process.env.PARITY_BIN
const oracleScript = new URL('./events_api_oracle.mjs', import.meta.url).pathname

function runOracle(request) {
  const result = spawnSync(process.execPath, [oracleScript], {
    input: JSON.stringify(request),
    stdio: ['pipe', 'pipe', 'pipe', 'pipe'],
    maxBuffer: 16 * 1024 * 1024,
  })
  if (result.status !== 0) {
    throw new Error(`events oracle failed: ${result.stderr?.toString()}`)
  }
  return JSON.parse(result.output[3].toString())
}

function runGo(request) {
  const result = spawnSync(parityBinary, ['server.events'], {
    input: JSON.stringify(request),
    maxBuffer: 16 * 1024 * 1024,
  })
  if (result.status !== 0) {
    throw new Error(`parity binary failed: ${result.stderr.toString()}`)
  }
  return JSON.parse(result.stdout.toString())
}

const events = [
  { type: 'userAction', targetIds: ['a'], actions: [{ action: 'addTag', value: 'x' }] },
  { type: 'userAction', targetIds: [], actions: [{ action: 'addTag' }] },
  { type: 'userAction', targetIds: ['a'], actions: [] },
  { type: 'userAction', targetIds: ['a'] },
  { type: 'userAction', actions: [{ action: 'addTag' }] },
  { type: 'userAction' },
  // Any other type needs nothing beyond the type itself.
  { type: 'somethingElse' },
  { type: 'somethingElse', targetIds: [] },
  { type: '' },
  {},
  { targetIds: ['a'], actions: ['x'] },
  { type: null },
  { type: 0 },
  { type: false },
  // The emptiness test reads a length property, so a string passes.
  { type: 'userAction', targetIds: 'ab', actions: 'cd' },
  { type: 'userAction', targetIds: '', actions: 'cd' },
  { type: 'userAction', targetIds: 5, actions: 5 },
]

test('pushed event validation matches the oracle', () => {
  const request = { events }
  const oracle = runOracle(request)
  const go = runGo(request)
  for (const [index, event] of events.entries()) {
    assertParity(
      `event ${JSON.stringify(event)}`,
      go.results[index],
      oracle.results[index],
    )
  }
  assert.ok(oracle.results.some(result => result.status == 201))
  assert.ok(oracle.results.some(result => result.status == 400))
})

test('a rejected event answers with the api error body', () => {
  const request = { events: [{}] }
  const oracle = runOracle(request)
  assert.equal(oracle.results[0].status, 400)
  assert.equal(
    oracle.results[0].body,
    '{"error":{"code":400,"message":"Invalid event data"}}',
  )
  assertParity('rejection body', runGo(request), oracle)
})

test('the event stream headers match the oracle', () => {
  const request = { stream: true, events: [] }
  const oracle = runOracle(request)
  assert.equal(oracle.status, 200)
  assert.equal(oracle.contentType, 'text/event-stream')
  assert.equal(oracle.cacheControl, 'no-cache')
  assert.equal(oracle.contentEncoding, 'none')
  assertParity('stream headers', runGo(request), oracle)
})

/** Verifies a one-field perturbation is rejected by the shared comparator. */
test('events parity comparator has teeth', () => {
  const request = { events: [{ type: 'somethingElse' }] }
  const expected = runOracle(request)
  const perturbed = structuredClone(expected)
  perturbed.results[0].status = 400
  assert.throws(
    () => assertParity('perturbed events', perturbed, expected),
    /perturbed events parity mismatch/,
  )
})
