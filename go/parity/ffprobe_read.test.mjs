import assert from 'node:assert/strict'
import { spawnSync } from 'node:child_process'
import test from 'node:test'

import { assertParity } from './compare.mjs'

const parityBinary = process.env.PARITY_BIN
const oracleScript = new URL('./ffprobe_read_oracle.mjs', import.meta.url).pathname
const fixture = new URL('./fixtures/clip.mp4', import.meta.url).pathname
const ffprobe = new URL(
  '../../node_modules/.pnpm/@ffprobe-installer+linux-x64@5.1.0/node_modules/@ffprobe-installer/linux-x64/ffprobe',
  import.meta.url,
).pathname

function runOracle(file) {
  const result = spawnSync(process.execPath, [oracleScript], {
    input: JSON.stringify({ file, ffprobe }),
    stdio: ['pipe', 'pipe', 'pipe', 'pipe'],
    maxBuffer: 16 * 1024 * 1024,
    timeout: 60000,
  })
  if (result.status !== 0) {
    throw new Error(`ffprobe read oracle failed: ${result.stderr?.toString()}`)
  }
  return JSON.parse(result.output[3].toString())
}

function runGo(file) {
  const result = spawnSync(parityBinary, ['extractor.ffprobe-read'], {
    input: JSON.stringify({ ffprobe, file }),
    maxBuffer: 16 * 1024 * 1024,
    timeout: 60000,
  })
  if (result.status !== 0) {
    throw new Error(`parity binary failed: ${result.stderr.toString()}`)
  }
  return JSON.parse(result.stdout.toString())
}

test('the probed video metadata matches the oracle', () => {
  const oracle = runOracle(fixture)
  assert.equal(oracle.error, null)
  assertParity('ffprobe payload', runGo(fixture), oracle)
})

test('the stored metadata carries the gallery version', () => {
  const { data } = runOracle(fixture)
  assert.deepEqual(data._gallery, { version: 2 })
  assert.ok(Array.isArray(data.streams))
  assert.ok(data.format)
  assertParity('gallery version', runGo(fixture).data._gallery, data._gallery)
})

test('the stream description matches the oracle', () => {
  const { data } = runOracle(fixture)
  const stream = data.streams[0]
  assert.equal(stream.codec_type, 'video')
  assert.equal(stream.width, 32)
  assert.equal(stream.height, 24)
  assertParity('streams', runGo(fixture).data.streams, data.streams)
})

/** Verifies a one-field perturbation is rejected by the shared comparator. */
test('ffprobe read parity comparator has teeth', () => {
  const expected = runOracle(fixture)
  const perturbed = structuredClone(expected)
  perturbed.data._gallery.version = 3
  assert.throws(
    () => assertParity('perturbed ffprobe', perturbed, expected),
    /perturbed ffprobe parity mismatch/,
  )
})
