import assert from 'node:assert/strict'
import { spawnSync } from 'node:child_process'
import test from 'node:test'

import { assertParity } from './compare.mjs'

const parityBinary = process.env.PARITY_BIN
const oracleScript = new URL('./query_compare_oracle.mjs', import.meta.url).pathname

function runOracle(request) {
  const result = spawnSync(process.execPath, [oracleScript], {
    input: JSON.stringify(request),
    stdio: ['pipe', 'pipe', 'pipe', 'pipe'],
    maxBuffer: 16 * 1024 * 1024,
  })
  if (result.status !== 0) {
    throw new Error(`query compare oracle failed: ${result.stderr?.toString()}`)
  }
  return JSON.parse(result.output[3].toString())
}

function runGo(request) {
  const result = spawnSync(parityBinary, ['query.compare'], {
    input: JSON.stringify(request),
    maxBuffer: 16 * 1024 * 1024,
  })
  if (result.status !== 0) {
    throw new Error(`parity binary failed: ${result.stderr.toString()}`)
  }
  return JSON.parse(result.stdout.toString())
}

// The loose operator is not applied to numbers: a number has no includes, so
// the comparison throws rather than not matching. See BUGS.md RV24.
const numericOps = ['=', '!=', '<', '<=', '>', '>=', '?']
const ops = ['=', '!=', '<', '<=', '>', '>=', '~', '?']

const request = {
  ops,
  numericOps,
  durations: ['5', '90', '1:30', '01:30', '1:00:00', '10:00:00', 'abc', '', '1:2:3:4'],
  durationProbes: [5, 90, 3600, 36000, 0, 63],
  ratios: ['1.5', '2', '16/9', '4/3', '1/1', 'abc', '', '0/1', '1.5.5'],
  ratioProbes: [[3, 2], [16, 9], [4, 3], [1, 1], [1920, 1080], [0, 0]],
  sizes: ['1024', '1k', '1K', '1kb', '1M', '2g', '1t', 'abc', '', '1x'],
  sizeProbes: [1024, 1000, 1048576, 2147483648, 1099511627776, 0],
  numbers: [[1, 2], [2, 1], [2, 2], [0, 0], [-1, 1], [0, 1]],
  texts: [['abc', 'abc'], ['abc', 'ab'], ['ab', 'abc'], ['', ''], ['abc', '']],
  lists: [
    { values: ['a', 'b'], right: 'a', present: true },
    { values: ['a', 'b'], right: 'c', present: true },
    { values: [], right: 'a', present: true },
    // An entry without the list matches only the negated operator.
    { values: [], right: 'a', present: false },
    { values: ['abc'], right: 'b', present: true },
  ],
}

test('the comparison helpers match the oracle', () => {
  const oracle = runOracle(request)
  const go = runGo(request)
  assertParity('numbers', go.numbers, oracle.numbers)
  assertParity('texts', go.texts, oracle.texts)
  assertParity('lists', go.lists, oracle.lists)
})

test('the value parsers match the oracle', () => {
  const oracle = runOracle(request)
  const go = runGo(request)
  assertParity('durations', go.durations, oracle.durations)
  assertParity('ratios', go.ratios, oracle.ratios)
  assertParity('sizes', go.sizes, oracle.sizes)
})

test('a duration is read as seconds, minutes or hours', () => {
  const oracle = runOracle(request)
  // 1:30 is ninety seconds and 1:00:00 is an hour.
  assert.deepEqual(oracle.durations[2], [false, true, false, false, false, false])
  assert.deepEqual(oracle.durations[4], [false, false, true, false, false, false])
  // An unparsable duration builds no filter at all.
  assert.equal(oracle.durations[6], null)
})

test('a size suffix multiplies by powers of two', () => {
  const oracle = runOracle(request)
  // 1k is 1024 bytes, not 1000.
  assert.deepEqual(oracle.sizes[1], [true, false, false, false, false, false])
  assert.deepEqual(oracle.sizes[4], [false, false, true, false, false, false])
})

/** Verifies a one-field perturbation is rejected by the shared comparator. */
test('query compare parity comparator has teeth', () => {
  const expected = runOracle(request)
  const perturbed = structuredClone(expected)
  perturbed.numbers[0] = !perturbed.numbers[0]
  assert.throws(
    () => assertParity('perturbed compare', perturbed.numbers, expected.numbers),
    /perturbed compare parity mismatch/,
  )
})
