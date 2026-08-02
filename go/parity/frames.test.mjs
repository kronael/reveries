import assert from 'node:assert/strict'
import { spawnSync } from 'node:child_process'
import test from 'node:test'

import { assertParity } from './compare.mjs'

const parityBinary = process.env.PARITY_BIN
const oracleScript = new URL('./frames_oracle.mjs', import.meta.url).pathname

function runOracle(request) {
  const result = spawnSync(process.execPath, [oracleScript], {
    input: JSON.stringify(request),
    stdio: ['pipe', 'pipe', 'pipe', 'pipe'],
    maxBuffer: 16 * 1024 * 1024,
  })
  if (result.status !== 0) {
    throw new Error(`frames oracle failed: ${result.stderr?.toString()}`)
  }
  return JSON.parse(result.output[3].toString())
}

function runGo(request) {
  const result = spawnSync(parityBinary, ['extractor.frames'], {
    input: JSON.stringify(request),
    maxBuffer: 16 * 1024 * 1024,
  })
  if (result.status !== 0) {
    throw new Error(`parity binary failed: ${result.stderr.toString()}`)
  }
  return JSON.parse(result.stdout.toString())
}

const entry = (name, type, files) => ({
  sha1sum: name.repeat(40).slice(0, 40),
  indexName: 'files',
  filename: `${name}.mp4`,
  type,
  files,
})

const produced = ['abc-video-frame-001.jpg', 'abc-video-frame-002.jpg']

const cases = [
  {
    label: 'a video with a preview is processed',
    entries: [entry('a', 'video', ['video-preview-720.mp4'])],
  },
  {
    label: 'a video without a preview is skipped',
    entries: [entry('b', 'video', [])],
  },
  {
    label: 'a video that already has frames is skipped',
    entries: [entry('c', 'video', ['video-preview-720.mp4', 'video-frame-001.jpg'])],
  },
  {
    label: 'an image is skipped',
    entries: [entry('d', 'image', ['video-preview-720.mp4'])],
  },
  {
    label: 'several videos are processed in order',
    entries: [
      entry('e', 'video', ['video-preview-720.mp4']),
      entry('f', 'image', ['video-preview-720.mp4']),
      entry('0', 'video', ['video-preview-720.mp4']),
    ],
  },
]

test('the video frame stage matches the oracle', () => {
  for (const testCase of cases) {
    const request = { entries: testCase.entries, frameCount: 4, produced }
    assertParity(`frames ${testCase.label}`, runGo(request), runOracle(request))
  }
})

test('a failing extraction records nothing', () => {
  const request = {
    entries: [entry('a', 'video', ['video-preview-720.mp4'])],
    frameCount: 4,
    produced,
    fail: true,
  }
  const oracle = runOracle(request)
  assert.deepEqual(oracle.added, [])
  assert.equal(oracle.requests.length, 1)
  assertParity('failed extraction', runGo(request), oracle)
})

test('the frame marks are spread from the start', () => {
  for (const frameCount of [1, 2, 3, 4, 5, 8, 10]) {
    const request = { entries: [], frameCount, produced }
    const oracle = runOracle(request)
    assert.equal(oracle.timemarks.length, frameCount)
    assert.equal(oracle.timemarks[0], '0.0%')
    assertParity(`timemarks ${frameCount}`, runGo(request).timemarks, oracle.timemarks)
  }
})

/** Verifies a one-field perturbation is rejected by the shared comparator. */
test('frames parity comparator has teeth', () => {
  const request = {
    entries: [entry('a', 'video', ['video-preview-720.mp4'])],
    frameCount: 4,
    produced,
  }
  const expected = runOracle(request)
  const perturbed = structuredClone(expected)
  perturbed.requests[0].frameCount = 9
  assert.throws(
    () => assertParity('perturbed frames', perturbed, expected),
    /perturbed frames parity mismatch/,
  )
})
