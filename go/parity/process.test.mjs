import assert from 'node:assert/strict'
import { spawnSync } from 'node:child_process'
import test from 'node:test'

import { assertParity } from './compare.mjs'

const parityBinary = process.env.PARITY_BIN
const oracleScript = new URL('./process_oracle.mjs', import.meta.url).pathname

function runOracle(request) {
  const result = spawnSync(process.execPath, [oracleScript], {
    input: JSON.stringify(request),
    stdio: ['pipe', 'pipe', 'pipe', 'pipe'],
    maxBuffer: 16 * 1024 * 1024,
    timeout: 30000,
  })
  if (result.status !== 0) {
    throw new Error(`process oracle failed: ${result.stderr?.toString()}`)
  }
  return JSON.parse(result.output[3].toString())
}

function runGo(request) {
  const result = spawnSync(parityBinary, ['process.manager'], {
    input: JSON.stringify(request),
    maxBuffer: 16 * 1024 * 1024,
    timeout: 30000,
  })
  if (result.status !== 0) {
    throw new Error(`parity binary failed: ${result.stderr.toString()}`)
  }
  return JSON.parse(result.stdout.toString())
}

const cases = [
  { label: 'no children', children: [] },
  {
    label: 'one child that stops on the signal',
    children: [{ script: 'sleep 30', terminateTimeout: 500 }],
  },
  {
    label: 'several children',
    children: [
      { script: 'sleep 30', terminateTimeout: 500 },
      { script: 'sleep 30', terminateTimeout: 500 },
    ],
  },
  {
    // A child that ignores the first signal is terminated after the timeout.
    label: 'a child that ignores the signal',
    children: [{ script: 'trap "" INT; sleep 30', terminateTimeout: 300 }],
  },
  {
    label: 'a mix of obedient and stubborn children',
    children: [
      { script: 'sleep 30', terminateTimeout: 300 },
      { script: 'trap "" INT; sleep 30', terminateTimeout: 300 },
    ],
  },
  {
    label: 'a child that already exited',
    children: [{ script: 'exit 0', terminateTimeout: 500, waitForExit: true }],
  },
  {
    label: 'a child that already failed',
    children: [{ script: 'exit 3', terminateTimeout: 500, waitForExit: true }],
  },
]

test('process shutdown matches the oracle', () => {
  for (const testCase of cases) {
    const request = { children: testCase.children, signal: 'SIGINT' }
    assertParity(`shutdown ${testCase.label}`, runGo(request), runOracle(request))
  }
})

test('the manager reports itself stopped only after killing', () => {
  const request = { children: [{ script: 'sleep 30', terminateTimeout: 500 }], signal: 'SIGINT' }
  const oracle = runOracle(request)
  assert.equal(oracle.stoppedBefore, false)
  assert.equal(oracle.stoppedAfter, true)
  assert.deepEqual(oracle.childrenStopped, [true])
  assertParity('stopped flag', runGo(request), oracle)
})

test('an already exited child is no longer managed', () => {
  const request = {
    children: [{ script: 'exit 3', terminateTimeout: 500, waitForExit: true }],
    signal: 'SIGINT',
  }
  const oracle = runOracle(request)
  // A child is forgotten as soon as it exits, so nothing is left to kill.
  assert.deepEqual(oracle.codes, [])
  assert.deepEqual(oracle.childrenStopped, [true])
  assertParity('already exited', runGo(request), oracle)
})

/** Verifies a one-field perturbation is rejected by the shared comparator. */
test('process parity comparator has teeth', () => {
  const request = { children: [], signal: 'SIGINT' }
  const expected = runOracle(request)
  const perturbed = { ...expected, stoppedAfter: false }
  assert.throws(
    () => assertParity('perturbed shutdown', perturbed, expected),
    /perturbed shutdown parity mismatch/,
  )
})
