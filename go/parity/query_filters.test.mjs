import assert from 'node:assert/strict'
import { spawnSync } from 'node:child_process'
import test from 'node:test'

import { assertParity } from './compare.mjs'

const parityBinary = process.env.PARITY_BIN
const oracleScript = new URL('./query_filters_oracle.mjs', import.meta.url).pathname

function runOracle(request) {
  const result = spawnSync(process.execPath, [oracleScript], {
    input: JSON.stringify(request),
    stdio: ['pipe', 'pipe', 'pipe', 'pipe'],
    maxBuffer: 16 * 1024 * 1024,
  })
  if (result.status !== 0) {
    throw new Error(`query filters oracle failed: ${result.stderr?.toString()}`)
  }
  return JSON.parse(result.output[3].toString())
}

function runGo(request) {
  const result = spawnSync(parityBinary, ['query.filters'], {
    input: JSON.stringify(request),
    maxBuffer: 16 * 1024 * 1024,
  })
  if (result.status !== 0) {
    throw new Error(`parity binary failed: ${result.stderr.toString()}`)
  }
  return JSON.parse(result.stdout.toString())
}

const request = {
  keys: [
    'make', 'model', 'country', 'city', 'latitude', 'longitude',
    'tags', 'faces', 'objects', 'files', 'unknown', 'id',
  ],
  tags: ['Holiday', 'beach'],
  entries: [
    {},
    { make: 'TestCam', model: '', country: null },
    { latitude: 48.1, longitude: 11.5 },
    // The origin counts as unset.
    { latitude: 0, longitude: 0 },
    { latitude: '48.1' },
    { tags: ['holiday'], faces: [], objects: [{ x: 1 }], files: ['a'] },
    { tags: [] },
    { tags: ['BEACH', 'other'] },
    { tags: ['unrelated'] },
    // A string tags value is deliberately absent: it crashes the oracle,
    // which has no value to compare. See BUGS.md RV22.
    { id: 'abcdef' },
  ],
}

test('the exists and list filters match the oracle', () => {
  const oracle = runOracle(request)
  const go = runGo(request)
  assertParity('exists', go.exists, oracle.exists)
  assertParity('in list', go.inList, oracle.inList)
})

test('an unusable key matches everything and is reported', () => {
  const single = { keys: ['unknown'], tags: ['a'], entries: [{}, { unknown: 'x' }] }
  const oracle = runOracle(single)
  assert.deepEqual(oracle.exists, [true, true])
  assert.deepEqual(oracle.unknownExists, ['Unknown exists mapping. key=unknown is unknown'])
  assertParity('unknown key', runGo(single), oracle)
})

test('tag matching ignores case on both sides', () => {
  const single = {
    keys: ['tags'],
    tags: ['Holiday'],
    entries: [{ tags: ['HOLIDAY'] }, { tags: ['holiday'] }, { tags: ['other'] }],
  }
  const oracle = runOracle(single)
  assert.deepEqual(oracle.inList, [true, true, false])
  assertParity('tag case', runGo(single), oracle)
})

/** Verifies a one-field perturbation is rejected by the shared comparator. */
test('query filters parity comparator has teeth', () => {
  const expected = runOracle(request)
  const perturbed = structuredClone(expected)
  perturbed.exists[0] = !perturbed.exists[0]
  assert.throws(
    () => assertParity('perturbed filters', perturbed.exists, expected.exists),
    /perturbed filters parity mismatch/,
  )
})
