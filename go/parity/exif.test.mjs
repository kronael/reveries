import assert from 'node:assert/strict'
import { spawnSync } from 'node:child_process'
import test from 'node:test'

import { assertParity } from './compare.mjs'

const parityBinary = process.env.PARITY_BIN
const oracleScript = new URL('./exif_oracle.mjs', import.meta.url).pathname

function runOracle(request) {
  const result = spawnSync(process.execPath, [oracleScript], {
    input: JSON.stringify(request),
    stdio: ['pipe', 'pipe', 'pipe', 'pipe'],
    maxBuffer: 16 * 1024 * 1024,
  })
  if (result.status !== 0) {
    throw new Error(`exif oracle failed: ${result.stderr?.toString()}`)
  }
  return JSON.parse(result.output[3].toString())
}

function runGo(request) {
  const result = spawnSync(parityBinary, ['extractor.exif'], {
    input: JSON.stringify(request),
    maxBuffer: 16 * 1024 * 1024,
  })
  if (result.status !== 0) {
    throw new Error(`parity binary failed: ${result.stderr.toString()}`)
  }
  return JSON.parse(result.stdout.toString())
}

const cases = [
  { type: 'image', files: [] },
  { type: 'rawImage', files: [] },
  { type: 'video', files: [] },
  { type: 'meta', files: [] },
  { type: 'other', files: [] },
  { type: '', files: [] },
  { type: 'Image', files: [] },
  { type: 'image', files: ['exif.json'] },
  { type: 'video', files: ['exif.json'] },
  { type: 'image', files: ['image-preview-800.jpg'] },
  { type: 'other', files: ['exif.json'] },
]

test('the exif extraction gate matches the oracle', () => {
  const request = {
    entries: cases.map((entry, index) => ({
      sha1sum: String(index).repeat(40).slice(0, 40),
      indexName: 'files',
      filename: `${index}.jpg`,
      files: entry.files,
    })),
    types: cases.map(entry => entry.type),
  }
  const oracle = runOracle(request)
  assert.equal(oracle.suffix, 'exif.json')
  assert.deepEqual(
    oracle.tested,
    [true, true, true, true, false, false, false, false, false, true, false],
  )
  assertParity('exif gate', runGo(request), oracle)
})

/** Verifies a one-field perturbation is rejected by the shared comparator. */
test('exif parity comparator has teeth', () => {
  const request = {
    entries: [{ sha1sum: 'a'.repeat(40), indexName: 'files', filename: 'a.jpg', files: [] }],
    types: ['image'],
  }
  const expected = runOracle(request)
  const perturbed = { ...expected, tested: [false] }
  assert.throws(
    () => assertParity('perturbed exif', perturbed, expected),
    /perturbed exif parity mismatch/,
  )
})
