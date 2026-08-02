import assert from 'node:assert/strict'
import { spawnSync } from 'node:child_process'
import test from 'node:test'

import { assertParity } from './compare.mjs'

const parityBinary = process.env.PARITY_BIN
const oracleScript = new URL('./query_table_oracle.mjs', import.meta.url).pathname

function runOracle(request) {
  const result = spawnSync(process.execPath, [oracleScript], {
    input: JSON.stringify(request),
    stdio: ['pipe', 'pipe', 'pipe', 'pipe'],
    maxBuffer: 16 * 1024 * 1024,
  })
  if (result.status !== 0) {
    throw new Error(`query table oracle failed: ${result.stderr?.toString()}`)
  }
  return JSON.parse(result.output[3].toString())
}

function runGo(request) {
  const result = spawnSync(parityBinary, ['query.table'], {
    input: JSON.stringify(request),
    maxBuffer: 16 * 1024 * 1024,
  })
  if (result.status !== 0) {
    throw new Error(`parity binary failed: ${result.stderr.toString()}`)
  }
  return JSON.parse(result.stdout.toString())
}

const entries = [
  {
    id: 'abcdef0123456789', type: 'image', make: 'TestCam', model: 'Pixel 8',
    city: 'Munich', date: '2026-01-02T03:04:05.000Z', width: 1920, height: 1080,
    iso: 400, latitude: 48.1, longitude: 11.5, duration: 0,
    files: [{ index: 'files', filename: 'holiday/beach.jpg', size: 2048 }],
    tags: ['Holiday'], objects: [{ class: 'Dog' }],
  },
  {
    id: 'fedcba9876543210', type: 'video', make: 'OtherCam',
    date: '2025-06-15T10:20:30.000Z', width: 640, height: 480, duration: 90,
    files: [{ index: 'archive', filename: 'clips/party.mp4', size: 1048576 }],
    tags: [], objects: [],
  },
  { id: 'no-files', type: 'image', date: '2024-01-01T00:00:00.000Z' },
]

const cases = [
  { key: 'id', op: '=', value: 'abcde' },
  { key: 'id', op: '=', value: 'abc' },
  { key: 'id', op: '!=', value: 'abcde' },
  { key: 'id', op: '~', value: 'cdef0' },
  { key: 'make', op: '=', value: 'testcam' },
  { key: 'make', op: '~', value: 'cam' },
  { key: 'make', op: '!=', value: 'testcam' },
  { key: 'model', op: '=', value: 'pixel 8' },
  { key: 'city', op: '=', value: 'munich' },
  { key: 'type', op: '=', value: 'image' },
  { key: 'type', op: '=', value: 'bogus' },
  { key: 'index', op: '=', value: 'files' },
  { key: 'file', op: '~', value: 'beach' },
  { key: 'path', op: '=', value: 'holiday' },
  { key: 'filename', op: '=', value: 'beach.jpg' },
  { key: 'ext', op: '=', value: 'jpg' },
  { key: 'ext', op: '=', value: 'MP4' },
  { key: 'filesize', op: '>', value: '1k' },
  { key: 'filesize', op: '<', value: '1M' },
  { key: 'filesize', op: '=', value: '2048' },
  { key: 'year', op: '=', value: '2026' },
  { key: 'year', op: '<', value: '2026' },
  { key: 'month', op: '=', value: '1' },
  { key: 'day', op: '>=', value: '2' },
  { key: 'date', op: '=', value: '2026-01-02' },
  { key: 'date', op: '<', value: '2026-01-01' },
  { key: 'width', op: '>', value: '1000' },
  { key: 'height', op: '<=', value: '480' },
  { key: 'iso', op: '=', value: '400' },
  { key: 'ratio', op: '>', value: '1.5' },
  { key: 'ratio', op: '=', value: '16/9' },
  { key: 'ratio', op: '=', value: '4/3' },
  { key: 'duration', op: '>', value: '30' },
  { key: 'duration', op: '=', value: '1:30' },
  { key: 'latitude', op: '>', value: '48' },
  { key: 'longitude', op: '<', value: '12' },
  { key: 'tag', op: '=', value: 'holiday' },
  { key: 'tag', op: '!=', value: 'holiday' },
  { key: 'object', op: '=', value: 'dog' },
  { key: 'object', op: '~', value: 'do' },
  // A key, operator or value the table cannot serve matches everything.
  { key: 'unknown', op: '=', value: 'x' },
  { key: 'width', op: '=', value: 'abc' },
  { key: 'type', op: '<', value: 'image' },
  { key: 'date', op: '=', value: 'not-a-date' },
]

test('the comparison table matches the oracle', () => {
  const request = { cases, entries }
  const oracle = runOracle(request)
  const go = runGo(request)
  assertParity('supported', go.supported, oracle.supported)
  assertParity('matches', go.matches, oracle.matches)
})

test('a short id never matches', () => {
  const request = { cases: [{ key: 'id', op: '=', value: 'abc' }], entries }
  const oracle = runOracle(request)
  // A stray short word cannot select the whole library.
  assert.deepEqual(oracle.matches, [false, false, false])
  assertParity('short id', runGo(request).matches, oracle.matches)
})

test('an unusable comparison matches everything', () => {
  const request = { cases: [{ key: 'unknown', op: '=', value: 'x' }], entries }
  const oracle = runOracle(request)
  assert.deepEqual(oracle.supported, [false])
  assert.deepEqual(oracle.matches, [true, true, true])
  assertParity('unusable', runGo(request), oracle)
})

/** Verifies a one-field perturbation is rejected by the shared comparator. */
test('query table parity comparator has teeth', () => {
  const request = { cases: [{ key: 'make', op: '=', value: 'testcam' }], entries }
  const expected = runOracle(request)
  const perturbed = structuredClone(expected)
  perturbed.matches[0] = !perturbed.matches[0]
  assert.throws(
    () => assertParity('perturbed table', perturbed.matches, expected.matches),
    /perturbed table parity mismatch/,
  )
})
