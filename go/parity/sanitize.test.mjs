import assert from 'node:assert/strict'
import { spawnSync } from 'node:child_process'
import test from 'node:test'

import { assertParity } from './compare.mjs'

const parityBinary = process.env.PARITY_BIN
const oracleScript = new URL('./sanitize_oracle.mjs', import.meta.url).pathname

function runOracle(request) {
  const result = spawnSync(process.execPath, [oracleScript], {
    input: JSON.stringify(request),
    stdio: ['pipe', 'pipe', 'pipe', 'pipe'],
    maxBuffer: 16 * 1024 * 1024,
  })
  if (result.status !== 0) {
    throw new Error(`sanitize oracle failed: ${result.stderr?.toString()}`)
  }
  return JSON.parse(result.output[3].toString())
}

function runGo(request) {
  const result = spawnSync(parityBinary, ['server.sanitize'], {
    input: JSON.stringify(request),
    maxBuffer: 16 * 1024 * 1024,
  })
  if (result.status !== 0) {
    throw new Error(`parity binary failed: ${result.stderr.toString()}`)
  }
  return JSON.parse(result.stdout.toString())
}

const values = [
  '0', '5', '10', '-5', '999', '  42  ', '+7', '-0',
  // parseInt stops at the first character that is not a digit.
  '12abc', '3.9', '1e3', '0x10', 'abc', '', ' ', null, [], ['7'], ['7', '8'],
  true, 5, 5.9, -5.9, 1e21, 0,
]

test('query parameter sanitising matches the oracle', () => {
  const cases = values.map(value => ({ value, min: 0, max: 100, defaultValue: 25 }))
  const request = { cases, pages: [] }
  const oracle = runOracle(request)
  const go = runGo(request)
  for (const [index, value] of values.entries()) {
    assertParity(`sanitize ${JSON.stringify(value)}`, go.values[index], oracle.values[index])
  }
})

test('the clamp bounds match the oracle', () => {
  const bounds = [
    { value: '50', min: 0, max: 10, defaultValue: 0 },
    { value: '-50', min: 5, max: 10, defaultValue: 0 },
    { value: 'x', min: 5, max: 10, defaultValue: 7 },
    { value: '5', min: 10, max: 0, defaultValue: 0 },
    { value: '5', min: 0, max: 0, defaultValue: 0 },
  ]
  const request = { cases: bounds, pages: [] }
  assertParity('bounds', runGo(request), runOracle(request))
})

test('database pagination matches the oracle', () => {
  const pages = [
    { offset: undefined, limit: undefined, length: 100 },
    { offset: '10', limit: '20', length: 100 },
    { offset: '200', limit: '500', length: 100 },
    { offset: '-5', limit: '-5', length: 100 },
    { offset: 'x', limit: 'x', length: 100 },
    { offset: 'x', limit: 'x', length: 5 },
    { offset: '0', limit: '0', length: 0 },
    { offset: '3', limit: 'abc', length: 7 },
  ]
  const request = { cases: [], pages }
  const oracle = runOracle(request)
  assertParity('pagination', runGo(request), oracle)
  assert.deepEqual(oracle.pages[4], { offset: 0, limit: 100 })
})

/** Verifies a one-field perturbation is rejected by the shared comparator. */
test('sanitize parity comparator has teeth', () => {
  const request = { cases: [{ value: '5', min: 0, max: 100, defaultValue: 0 }], pages: [] }
  const expected = runOracle(request)
  const perturbed = { ...expected, values: [6] }
  assert.throws(
    () => assertParity('perturbed sanitize', perturbed, expected),
    /perturbed sanitize parity mismatch/,
  )
})
