import assert from 'node:assert/strict'
import { spawnSync } from 'node:child_process'
import test from 'node:test'

import { assertParity } from './compare.mjs'

const parityBinary = process.env.PARITY_BIN
const oracleScript = new URL('./native_oracle.mjs', import.meta.url).pathname

function runOracle(request) {
  const result = spawnSync(process.execPath, [oracleScript], {
    input: JSON.stringify(request),
    stdio: ['pipe', 'pipe', 'pipe', 'pipe'],
    maxBuffer: 16 * 1024 * 1024,
  })
  if (result.status !== 0) {
    throw new Error(`native oracle failed: ${result.stderr?.toString()}`)
  }
  return JSON.parse(result.output[3].toString())
}

function runGo(request) {
  const result = spawnSync(parityBinary, ['extractor.native'], {
    input: JSON.stringify(request),
    maxBuffer: 16 * 1024 * 1024,
  })
  if (result.status !== 0) {
    throw new Error(`parity binary failed: ${result.stderr.toString()}`)
  }
  return JSON.parse(result.stdout.toString())
}

const commands = ['ffmpeg', 'ffprobe', 'exiftool', '', 'with space', 'UPPER']

test('native command names match the oracle', () => {
  const request = { commands, useNative: [], tools: [] }
  const oracle = runOracle(request)
  assertParity('native names', runGo(request), oracle)
})

test('tool selection matches the oracle', () => {
  const configurations = [
    [],
    ['ffmpeg'],
    ['ffprobe'],
    ['ffmpeg', 'ffprobe'],
    ['exiftool'],
    ['FFMPEG'],
    ['ffmpeg2'],
  ]
  for (const useNative of configurations) {
    const request = { commands: [], useNative, tools: ['ffmpeg', 'ffprobe'] }
    const oracle = runOracle(request)
    assertParity(`useNative ${JSON.stringify(useNative)}`, runGo(request), oracle)
  }
})

test('a configured tool resolves to the bare system command on linux', () => {
  const request = { commands: ['ffmpeg'], useNative: ['ffmpeg'], tools: ['ffmpeg', 'ffprobe'] }
  const oracle = runOracle(request)
  assert.deepEqual(oracle.names, ['ffmpeg'])
  assert.deepEqual(oracle.uses, [true, false])
  assertParity('configured tool', runGo(request), oracle)
})

/** Verifies a one-field perturbation is rejected by the shared comparator. */
test('native parity comparator has teeth', () => {
  const request = { commands: ['ffmpeg'], useNative: [], tools: ['ffmpeg'] }
  const expected = runOracle(request)
  const perturbed = { ...expected, uses: [true] }
  assert.throws(
    () => assertParity('perturbed native', perturbed, expected),
    /perturbed native parity mismatch/,
  )
})
