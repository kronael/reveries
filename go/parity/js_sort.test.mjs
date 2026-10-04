import assert from 'node:assert/strict'
import { spawnSync } from 'node:child_process'
import test from 'node:test'

import { assertParity } from './compare.mjs'

const parityBinary = process.env.PARITY_BIN
const oracleScript = new URL('./js_sort_oracle.mjs', import.meta.url).pathname

function runOracle(request) {
  const result = spawnSync(process.execPath, [oracleScript], {
    input: JSON.stringify(request),
    stdio: ['pipe', 'pipe', 'pipe', 'pipe'],
    maxBuffer: 64 * 1024 * 1024,
  })
  if (result.status !== 0) {
    throw new Error(`js sort oracle failed: ${result.stderr?.toString()}`)
  }
  return JSON.parse(result.output[3].toString())
}

function runGo(request) {
  const result = spawnSync(parityBinary, ['common.js-sort'], {
    input: JSON.stringify(request),
    maxBuffer: 64 * 1024 * 1024,
  })
  if (result.status !== 0) {
    throw new Error(`parity binary failed: ${result.stderr.toString()}`)
  }
  return JSON.parse(result.stdout.toString())
}

function lcg(seed) {
  let state = seed
  return limit => {
    state = (Math.imul(state, 1664525) + 1013904223) >>> 0
    return Math.floor((state / 2 ** 32) * limit)
  }
}

const sizes = [0, 1, 2, 5, 31, 32, 33, 63, 64, 65, 200, 1000, 5000]

function cases() {
  const random = lcg(20261004)
  const result = []
  for (const size of sizes) {
    const items = Array.from({ length: size }, () => [random(4), random(6)])
    for (const direction of [1, -1]) {
      result.push({ label: `${size} entries, direction ${direction}`, items, direction, comparator: 'tie' })
    }
    result.push({ label: `${size} entries, consistent`, items, direction: 1, comparator: 'consistent' })
    result.push({ label: `${size} entries, arbitrary`, items, direction: 1, comparator: 'arbitrary' })
  }
  return result
}

test('sorting matches V8 for orderings, tie breaks and arbitrary comparators', () => {
  const request = { cases: cases() }
  const oracle = runOracle(request)
  const go = runGo(request)
  request.cases.forEach((testCase, index) => {
    assertParity(testCase.label, go.permutations[index], oracle.permutations[index])
  })
})

test('an arbitrary comparator makes V8 order what a stable sort would keep', () => {
  const request = { cases: cases().filter(testCase => testCase.items.length == 200) }
  const oracle = runOracle(request)
  const arbitrary = request.cases.findIndex(testCase => testCase.comparator == 'arbitrary')
  const identity = request.cases[arbitrary].items.map((_, index) => index)
  assert.notDeepEqual(oracle.permutations[arbitrary], identity)
})

/** Verifies a one-index perturbation is rejected by the shared comparator. */
test('js sort parity comparator has teeth', () => {
  const request = { cases: cases().filter(testCase => testCase.items.length == 33) }
  const expected = runOracle(request)
  const perturbed = structuredClone(expected)
  const order = perturbed.permutations[0]
  ;[order[0], order[1]] = [order[1], order[0]]
  assert.throws(
    () => assertParity('perturbed sort', perturbed, expected),
    /perturbed sort parity mismatch/,
  )
})
