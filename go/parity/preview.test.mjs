import assert from 'node:assert/strict'
import { spawnSync } from 'node:child_process'
import test from 'node:test'

import { assertParity } from './compare.mjs'

const parityBinary = process.env.PARITY_BIN
const oracleScript = new URL('./preview_oracle.mjs', import.meta.url).pathname

function runOracle(request) {
  const result = spawnSync(process.execPath, [oracleScript], {
    input: JSON.stringify(request),
    stdio: ['pipe', 'pipe', 'pipe', 'pipe'],
    maxBuffer: 16 * 1024 * 1024,
  })
  if (result.status !== 0) {
    throw new Error(`preview oracle failed: ${result.stderr?.toString()}`)
  }
  return JSON.parse(result.output[3].toString())
}

function runGo(request) {
  const result = spawnSync(parityBinary, ['extractor.preview'], {
    input: JSON.stringify(request),
    maxBuffer: 16 * 1024 * 1024,
  })
  if (result.status !== 0) {
    throw new Error(`parity binary failed: ${result.stderr.toString()}`)
  }
  return JSON.parse(result.stdout.toString())
}

const filenames = [
  'photo.jpg', 'photo.JPEG', 'photo.jpe', 'photo.png', 'photo.tif',
  'photo.tiff', 'photo.gif', 'photo.thm', 'photo.webp', 'photo.avif',
  'photo.heic', 'photo.mp4', 'photo.txt', 'photo', '.hidden',
  'archive.tar.gz', 'photo.JPG', 'photo.xjpegx',
]

const sizes = [1920, 1280, 800, 320, 128]

const cases = [
  { label: 'nothing exists yet', existing: [] },
  { label: 'the largest exists', existing: [1920] },
  { label: 'the two largest exist', existing: [1920, 1280] },
  { label: 'everything exists', existing: sizes },
  // A gap is filled from the preview before it.
  { label: 'a gap in the middle', existing: [1920, 800] },
  { label: 'only a small one exists', existing: [128] },
  { label: 'an unrelated size exists', existing: [640] },
]

test('the preview extension rules match the oracle', () => {
  const request = { filenames, previewSizes: sizes, existing: [] }
  const oracle = runOracle(request)
  const go = runGo(request)
  assertParity('extensions', go.extensions, oracle.extensions)
  assertParity('supported', go.supported, oracle.supported)
})

test('the resize plan matches the oracle', () => {
  for (const testCase of cases) {
    const request = { filenames: [], previewSizes: sizes, existing: testCase.existing }
    const oracle = runOracle(request)
    const go = runGo(request)
    assertParity(`plan ${testCase.label} created`, go.created, oracle.created)
    assertParity(`plan ${testCase.label} steps`, go.steps, oracle.steps)
  }
})

test('each preview is rendered from the one before it', () => {
  const request = { filenames: [], previewSizes: sizes, existing: [] }
  const oracle = runOracle(request)
  assert.deepEqual(oracle.created, sizes)
  // The first is rendered from the original, the rest from their predecessor.
  assert.equal(oracle.steps[0].fromSize, 0)
  assert.equal(oracle.steps[1].fromSize, 1920)
  assert.equal(oracle.steps[4].fromSize, 320)
  assertParity('cascade', runGo(request).steps, oracle.steps)
})

test('an unanchored extension rule accepts a surrounding name', () => {
  const request = { filenames: ['photo.xjpegx'], previewSizes: sizes, existing: [] }
  const oracle = runOracle(request)
  // The rule is not anchored, so an extension containing a known one passes.
  assert.equal(oracle.supported[0], true)
  assertParity('unanchored', runGo(request).supported, oracle.supported)
})

/** Verifies a one-field perturbation is rejected by the shared comparator. */
test('preview parity comparator has teeth', () => {
  const request = { filenames: ['photo.jpg'], previewSizes: sizes, existing: [] }
  const expected = runOracle(request)
  const perturbed = { ...expected, supported: [false] }
  assert.throws(
    () => assertParity('perturbed preview', perturbed.supported, expected.supported),
    /perturbed preview parity mismatch/,
  )
})
