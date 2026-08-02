import assert from 'node:assert/strict'
import { spawnSync } from 'node:child_process'
import test from 'node:test'

import { assertParity } from './compare.mjs'

const parityBinary = process.env.PARITY_BIN
const oracleScript = new URL('./ffprobe_oracle.mjs', import.meta.url).pathname

function runOracle(request) {
  const result = spawnSync(process.execPath, [oracleScript], {
    input: JSON.stringify(request),
    stdio: ['pipe', 'pipe', 'pipe', 'pipe'],
    maxBuffer: 16 * 1024 * 1024,
  })
  if (result.status !== 0) {
    throw new Error(`ffprobe oracle failed: ${result.stderr?.toString()}`)
  }
  return JSON.parse(result.output[3].toString())
}

function runGo(request) {
  const result = spawnSync(parityBinary, ['extractor.ffprobe'], {
    input: JSON.stringify(request),
    maxBuffer: 16 * 1024 * 1024,
  })
  if (result.status !== 0) {
    throw new Error(`parity binary failed: ${result.stderr.toString()}`)
  }
  return JSON.parse(result.stdout.toString())
}

const cases = [
  { type: 'video', metadata: null },
  { type: 'video', metadata: undefined },
  { type: 'video', metadata: {} },
  { type: 'video', metadata: { _gallery: {} } },
  { type: 'video', metadata: { _gallery: { version: 1 } } },
  { type: 'video', metadata: { _gallery: { version: 2 } } },
  { type: 'video', metadata: { _gallery: { version: 3 } } },
  // A falsy stored version falls back to one, which predates the format.
  { type: 'video', metadata: { _gallery: { version: 0 } } },
  { type: 'video', metadata: { streams: [], _gallery: { version: 2 } } },
  { type: 'image', metadata: null },
  { type: 'image', metadata: { _gallery: { version: 1 } } },
  { type: 'rawImage', metadata: null },
  { type: '', metadata: null },
  { type: 'Video', metadata: null },
]

test('the video metadata gate matches the oracle', () => {
  const request = {
    types: cases.map(entry => entry.type),
    metadata: cases.map(entry => entry.metadata ?? null),
  }
  const oracle = runOracle(request)
  assert.equal(oracle.suffix, 'ffprobe.json')
  assert.equal(oracle.version, 2)
  assert.deepEqual(
    oracle.tested,
    [true, true, true, true, true, false, false, true, false, false, false, false, false, false],
  )
  assertParity('ffprobe gate', runGo(request), oracle)
})

/** Verifies a one-field perturbation is rejected by the shared comparator. */
test('ffprobe parity comparator has teeth', () => {
  const request = { types: ['video'], metadata: [{ _gallery: { version: 2 } }] }
  const expected = runOracle(request)
  const perturbed = { ...expected, tested: [true] }
  assert.throws(
    () => assertParity('perturbed ffprobe', perturbed, expected),
    /perturbed ffprobe parity mismatch/,
  )
})
