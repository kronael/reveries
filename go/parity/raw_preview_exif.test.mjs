import { spawnSync } from 'node:child_process'
import test from 'node:test'

import { assertParity } from './compare.mjs'

const parityBinary = process.env.PARITY_BIN
const oracleScript = new URL('./raw_preview_exif_oracle.mjs', import.meta.url).pathname

function runOracle(request) {
  const result = spawnSync(process.execPath, [oracleScript], {
    input: JSON.stringify(request),
    stdio: ['pipe', 'pipe', 'pipe', 'pipe'],
    maxBuffer: 16 * 1024 * 1024,
  })
  if (result.status !== 0) {
    throw new Error(`raw preview exif oracle failed: ${result.stderr?.toString()}`)
  }
  return JSON.parse(result.output[3].toString())
}

function runGo(request) {
  const result = spawnSync(parityBinary, ['extractor.raw-preview'], {
    input: JSON.stringify(request),
    maxBuffer: 16 * 1024 * 1024,
  })
  if (result.status !== 0) {
    throw new Error(`parity binary failed: ${result.stderr.toString()}`)
  }
  return JSON.parse(result.stdout.toString())
}

const preview = 'raw-preview.jpg'
const previewExif = 'raw-preview-exif.json'

const cases = [
  // A raw preview without its exif data is selected and read.
  { existing: [preview] },
  // Once the exif data exists the entry is skipped.
  { existing: [preview, previewExif] },
  // Without a raw preview there is nothing to read.
  { existing: [] },
  { existing: [previewExif] },
  // Another stored file does not select the entry.
  { existing: ['image-preview-1920.jpg', 'exif.json'] },
  { existing: ['image-preview-1920.jpg', preview] },
  // The entry type is not consulted, only what is stored.
  { filename: 'a.jpg', existing: [preview] },
  { filename: 'a.mp4', existing: [preview] },
  { filename: 'no-extension', existing: [preview] },
]

test('the raw preview exif stage matches the oracle', () => {
  const request = { cases }
  assertParity('raw preview exif', runGo(request), runOracle(request))
})

test('raw preview exif parity comparator has teeth', () => {
  const request = { cases: [{ existing: [preview] }] }
  const oracle = runOracle(request)
  const perturbed = JSON.parse(JSON.stringify(oracle))
  perturbed.results[0].written = []
  let failed = false
  try {
    assertParity('raw preview exif', perturbed, oracle)
  } catch {
    failed = true
  }
  if (!failed) {
    throw new Error('the comparator accepted a perturbed result')
  }
})

/**
 * Pins the oracle's broken failure path, recorded as BUGS.md RV30. The catch
 * handler calls an undefined callback, so a failed exif read raises a
 * ReferenceError instead of logging a warning. The Go port reports the read
 * failure, which is a deliberate divergence; this test fails if the oracle is
 * ever fixed, so the divergence is revisited.
 */
test('a failed exif read raises a ReferenceError in the oracle', () => {
  const oracle = runOracle({ cases: [{ existing: [preview], readFails: true }] })
  const result = oracle.results[0]
  if (result.failure !== 'ReferenceError') {
    throw new Error(`oracle failure = ${result.failure}, want ReferenceError`)
  }
  // The local copy is still released and nothing is stored.
  if (result.written.length !== 0 || result.released.length !== 1) {
    throw new Error(`oracle recorded ${JSON.stringify(result)}`)
  }

  const go = runGo({ cases: [{ existing: [preview], readFails: true }] })
  const ported = go.results[0]
  if (ported.failure !== 'Error') {
    throw new Error(`go failure = ${ported.failure}, want Error`)
  }
  if (ported.written.length !== 0 || ported.released.length !== 1) {
    throw new Error(`go recorded ${JSON.stringify(ported)}`)
  }
})
