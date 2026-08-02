import assert from 'node:assert/strict'
import { spawnSync } from 'node:child_process'
import test from 'node:test'

import { assertParity } from './compare.mjs'
import { toWire } from './wire.mjs'

const parityBinary = process.env.PARITY_BIN
const oracleScript = new URL('./database_route_oracle.mjs', import.meta.url).pathname

function runOracle(request) {
  const result = spawnSync(process.execPath, [oracleScript], {
    input: JSON.stringify({ loaded: true, firstEntries: true, ...request }),
    stdio: ['pipe', 'pipe', 'pipe', 'pipe'],
    maxBuffer: 16 * 1024 * 1024,
    timeout: 60000,
  })
  if (result.status !== 0) {
    throw new Error(`first entries oracle failed: ${result.stderr?.toString()}`)
  }
  return JSON.parse(result.output[3].toString())
}

function runGo(request) {
  const result = spawnSync(parityBinary, ['server.first-entries'], {
    input: JSON.stringify(request),
    maxBuffer: 16 * 1024 * 1024,
  })
  if (result.status !== 0) {
    throw new Error(`parity binary failed: ${result.stderr.toString()}`)
  }
  return JSON.parse(result.stdout.toString())
}

const entry = name => ({ id: name.repeat(40).slice(0, 40), type: 'image' })
const entries = ['a', 'b', 'c', 'd', 'e'].map(entry)

const cases = [
  { label: 'fewer than the database holds', count: 2 },
  { label: 'exactly the database size', count: 5 },
  { label: 'more than the database holds', count: 10 },
  { label: 'none at all', count: 0 },
]

test('the first entries match the oracle', () => {
  for (const testCase of cases) {
    const oracle = runOracle({ entries, count: testCase.count, username: 'alice' })
    const go = runGo({
      entries: entries.map(toWire),
      count: testCase.count,
      username: 'alice',
    })
    assert.equal(
      go.entries.length,
      oracle.entries.length,
      `${testCase.label}: count`,
    )
    assertParity(`first entries ${testCase.label}`, go.entries.length, oracle.entries.length)
  }
})

test('an empty database yields no entries', () => {
  const oracle = runOracle({ entries: [], count: 5, username: '' })
  assert.deepEqual(oracle.entries, [])
  assertParity('empty database', runGo({ entries: [], count: 5 }).entries, oracle.entries)
})

test('the leading entries are returned in order', () => {
  const oracle = runOracle({ entries, count: 3, username: 'alice' })
  const ids = oracle.entries.map(text => JSON.parse(text).id)
  assert.deepEqual(ids, entries.slice(0, 3).map(item => item.id))
  const go = runGo({ entries: entries.map(toWire), count: 3, username: 'alice' })
  assert.equal(go.entries.length, 3)
})

/** Verifies a one-field perturbation is rejected by the shared comparator. */
test('first entries parity comparator has teeth', () => {
  const expected = runOracle({ entries, count: 2, username: '' })
  assert.throws(
    () => assertParity('perturbed first', 9, expected.entries.length),
    /perturbed first parity mismatch/,
  )
})
