import assert from 'node:assert/strict'
import { spawnSync } from 'node:child_process'
import test from 'node:test'

import { assertParity } from './compare.mjs'

const parityBinary = process.env.PARITY_BIN
const oracleScript = new URL('./query_order_oracle.mjs', import.meta.url).pathname

function runOracle(request) {
  const result = spawnSync(process.execPath, [oracleScript], {
    input: JSON.stringify(request),
    stdio: ['pipe', 'pipe', 'pipe', 'pipe'],
    maxBuffer: 16 * 1024 * 1024,
  })
  if (result.status !== 0) {
    throw new Error(`query order oracle failed: ${result.stderr?.toString()}`)
  }
  return JSON.parse(result.output[3].toString())
}

function runGo(request) {
  const result = spawnSync(parityBinary, ['query.order'], {
    input: JSON.stringify(request),
    maxBuffer: 16 * 1024 * 1024,
  })
  if (result.status !== 0) {
    throw new Error(`parity binary failed: ${result.stderr.toString()}`)
  }
  return JSON.parse(result.stdout.toString())
}

const entries = [
  { id: 'a', date: '2026-01-01', width: 100, height: 50, duration: 10, updated: 3, files: [{ size: 10 }], tags: ['x'] },
  { id: 'b', date: '2026-01-03', width: 300, height: 20, duration: 5, updated: 1, files: [{ size: 30 }, { size: 1 }], tags: [] },
  { id: 'c', date: '2026-01-02', width: 200, height: 90, duration: 20, updated: 2, files: [], tags: ['x', 'y'] },
  { id: 'd', date: '2026-01-04', files: [{ size: 5 }] },
  { id: 'e', date: '2026-01-05', width: 200, height: 90, duration: 20, updated: 2, files: [{ size: 30 }], tags: ['x', 'y'] },
]

const keyCases = ['date', 'updated', 'duration', 'width', 'height', 'filesize', 'unknown']
const countCases = ['files', 'tags', 'faces', 'objects', 'unknown']

test('ordering by a key matches the oracle', () => {
  for (const key of keyCases) {
    const request = { key, count: false, entries }
    const oracle = runOracle(request)
    const go = runGo(request)
    assertParity(`order by ${key}`, go.order, oracle.order)
    assert.equal(go.direction, oracle.direction, `${key}: direction`)
  }
})

test('ordering by a count matches the oracle', () => {
  for (const key of countCases) {
    const request = { key, count: true, entries }
    const oracle = runOracle(request)
    const go = runGo(request)
    assertParity(`order by count of ${key}`, go.order, oracle.order)
    assert.equal(go.direction, oracle.direction, `${key}: direction`)
  }
})

test('an unusable key keeps the entries in order', () => {
  const request = { key: 'unknown', count: false, entries }
  const oracle = runOracle(request)
  assert.equal(oracle.known, false)
  assert.equal(oracle.direction, 'asc')
  assertParity('unknown key', runGo(request).order, oracle.order)
})

test('a missing value sorts after one that has it', () => {
  const request = { key: 'width', count: false, entries }
  const oracle = runOracle(request)
  // The entry without a width comes last however the ordering runs.
  assert.equal(oracle.order.at(-1), 'd')
  assertParity('missing value', runGo(request).order, oracle.order)
})

/** Verifies a one-field perturbation is rejected by the shared comparator. */
test('query order parity comparator has teeth', () => {
  const request = { key: 'date', count: false, entries }
  const expected = runOracle(request)
  const perturbed = [...expected.order].reverse()
  assert.throws(
    () => assertParity('perturbed order', perturbed, expected.order),
    /perturbed order parity mismatch/,
  )
})
