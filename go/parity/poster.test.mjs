import assert from 'node:assert/strict'
import { spawnSync } from 'node:child_process'
import test from 'node:test'

import { assertParity } from './compare.mjs'

const parityBinary = process.env.PARITY_BIN
const oracleScript = new URL('./poster_oracle.mjs', import.meta.url).pathname

function runOracle(request) {
  const result = spawnSync(process.execPath, [oracleScript], {
    input: JSON.stringify(request),
    stdio: ['pipe', 'pipe', 'pipe', 'pipe'],
    maxBuffer: 16 * 1024 * 1024,
  })
  if (result.status !== 0) {
    throw new Error(`poster oracle failed: ${result.stderr?.toString()}`)
  }
  return JSON.parse(result.output[3].toString())
}

function runGo(request) {
  const result = spawnSync(parityBinary, ['extractor.poster'], {
    input: JSON.stringify(request),
    maxBuffer: 16 * 1024 * 1024,
  })
  if (result.status !== 0) {
    throw new Error(`parity binary failed: ${result.stderr.toString()}`)
  }
  return JSON.parse(result.stdout.toString())
}

const sizes = [1920, 1280, 800, 320, 128]
const stream = (extra = {}) => ({ codec_type: 'video', width: 1920, height: 1080, ...extra })

const cases = [
  { label: 'a full size video', type: 'video', hasStreams: true, streams: [stream()] },
  {
    label: 'a small video limits the previews',
    type: 'video',
    hasStreams: true,
    streams: [stream({ width: 640, height: 480 })],
  },
  {
    label: 'a portrait video uses its longest edge',
    type: 'video',
    hasStreams: true,
    streams: [stream({ width: 480, height: 854 })],
  },
  {
    label: 'an audio stream is ignored',
    type: 'video',
    hasStreams: true,
    streams: [{ codec_type: 'audio' }, stream({ width: 320, height: 240 })],
  },
  {
    label: 'a stream without dimensions is ignored',
    type: 'video',
    hasStreams: true,
    streams: [{ codec_type: 'video' }, stream({ width: 800, height: 600 })],
  },
  {
    // Every stream unusable reduces to zero, which takes the fallback.
    label: 'no usable stream falls back to the largest preview',
    type: 'video',
    hasStreams: true,
    streams: [{ codec_type: 'audio' }],
  },
  { label: 'no probe data at all', type: 'video', hasStreams: false, streams: [] },
  {
    label: 'a zero dimension is ignored',
    type: 'video',
    hasStreams: true,
    streams: [stream({ width: 0, height: 1080 })],
  },
  { label: 'an image is not posted', type: 'image', hasStreams: false, streams: [] },
  {
    label: 'a video that already has a poster',
    type: 'video',
    hasStreams: true,
    streams: [stream()],
    hasPoster: true,
  },
]

test('the poster sizing matches the oracle', () => {
  for (const testCase of cases) {
    const request = {
      streams: testCase.streams,
      hasStreams: testCase.hasStreams,
      imagePreviewSizes: sizes,
      type: testCase.type,
      hasPoster: testCase.hasPoster ?? false,
    }
    assertParity(`poster ${testCase.label}`, runGo(request), runOracle(request))
  }
})

test('a small video renders only the previews it can fill', () => {
  const request = {
    streams: [stream({ width: 640, height: 480 })],
    hasStreams: true,
    imagePreviewSizes: sizes,
    type: 'video',
    hasPoster: false,
  }
  const oracle = runOracle(request)
  assert.equal(oracle.maxSize, 640)
  assert.deepEqual(oracle.previewSizes, [320, 128])
  assertParity('small video', runGo(request), oracle)
})

/** Verifies a one-field perturbation is rejected by the shared comparator. */
test('poster parity comparator has teeth', () => {
  const request = {
    streams: [stream()],
    hasStreams: true,
    imagePreviewSizes: sizes,
    type: 'video',
    hasPoster: false,
  }
  const expected = runOracle(request)
  const perturbed = { ...expected, maxSize: 1 }
  assert.throws(
    () => assertParity('perturbed poster', perturbed, expected),
    /perturbed poster parity mismatch/,
  )
})
