import assert from 'node:assert/strict'
import { spawnSync } from 'node:child_process'
import test from 'node:test'

import { assertParity } from './compare.mjs'

const parityBinary = process.env.PARITY_BIN
const oracleScript = new URL('./exif_read_oracle.mjs', import.meta.url).pathname
const fixture = new URL('./fixtures/photo.jpg', import.meta.url).pathname
const exiftool = new URL(
  '../../node_modules/.pnpm/exiftool-vendored.pl@12.78.0/node_modules/exiftool-vendored.pl/bin/exiftool',
  import.meta.url,
).pathname

function runOracle(file) {
  const result = spawnSync(process.execPath, [oracleScript], {
    input: JSON.stringify({ file }),
    stdio: ['pipe', 'pipe', 'pipe', 'pipe'],
    maxBuffer: 16 * 1024 * 1024,
    timeout: 60000,
  })
  if (result.status !== 0) {
    throw new Error(`exif read oracle failed: ${result.stderr?.toString()}`)
  }
  return JSON.parse(result.output[3].toString())
}

function runGo(file) {
  const result = spawnSync(parityBinary, ['extractor.exif-read'], {
    input: JSON.stringify({ exiftool, file }),
    maxBuffer: 16 * 1024 * 1024,
    timeout: 60000,
  })
  if (result.status !== 0) {
    throw new Error(`parity binary failed: ${result.stderr.toString()}`)
  }
  return JSON.parse(result.stdout.toString())
}

test('the extracted feature tags match the oracle', () => {
  const oracle = runOracle(fixture)
  assert.equal(oracle.error, null)
  assertParity('exif features', runGo(fixture), oracle)
})

test('the fixture carries the tags the pipeline reads', () => {
  const { features } = runOracle(fixture)
  assert.equal(features.Make, 'TestCam')
  assert.equal(features.Model, 'Pixel 8')
  assert.equal(features.ISO, 400)
  assert.equal(features.FNumber, 2.8)
  assert.equal(features.MIMEType, 'image/jpeg')
})

test('coordinates are read at full precision', () => {
  const { features } = runOracle(fixture)
  // The printed degrees, minutes and seconds round the value, so both sides
  // read the coordinates numerically.
  assert.equal(features.GPSLatitude, 48.1234566999444)
  assert.equal(features.GPSPosition, '48.1234566999444 11.5')
  assertParity('coordinates', runGo(fixture).features, features)
})

/** Verifies a one-field perturbation is rejected by the shared comparator. */
test('exif read parity comparator has teeth', () => {
  const expected = runOracle(fixture)
  const perturbed = structuredClone(expected)
  perturbed.features.Model = 'Other'
  assert.throws(
    () => assertParity('perturbed exif', perturbed, expected),
    /perturbed exif parity mismatch/,
  )
})
