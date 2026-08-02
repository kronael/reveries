import assert from 'node:assert/strict'
import { spawnSync } from 'node:child_process'
import test from 'node:test'

import { assertParity } from './compare.mjs'

const parityBinary = process.env.PARITY_BIN
const oracleScript = new URL('./query_executor_oracle.mjs', import.meta.url).pathname

function runOracle(request) {
  const result = spawnSync(process.execPath, [oracleScript], {
    input: JSON.stringify(request),
    stdio: ['pipe', 'pipe', 'pipe', 'pipe'],
    maxBuffer: 16 * 1024 * 1024,
  })
  if (result.status !== 0) {
    throw new Error(`query executor oracle failed: ${result.stderr?.toString()}`)
  }
  return JSON.parse(result.output[3].toString())
}

function runGo(request) {
  const result = spawnSync(parityBinary, ['plugins'], {
    input: JSON.stringify({ ...request, operation: 'queryExecutor' }),
    maxBuffer: 16 * 1024 * 1024,
  })
  if (result.status !== 0) {
    throw new Error(`parity binary failed: ${result.stderr.toString()}`)
  }
  return JSON.parse(result.stdout.toString())
}

const base = { baseRules: ['rule:a', 'rule:b'], baseText: 'entry text', contextHandler: false }

const cases = [
  { label: 'no plugins', queryPlugins: [] },
  {
    label: 'plugins sort by order',
    queryPlugins: [
      { name: 'third', order: 30 },
      { name: 'first', order: 10 },
      { name: 'second', order: 20 },
    ],
  },
  {
    // An unordered plugin sorts with the defaults, which are order one.
    label: 'an unordered plugin',
    queryPlugins: [{ name: 'ordered', order: 5 }, { name: 'plain' }],
  },
  {
    // The comparator claims "before" in both directions for equal orders, so
    // they end up reversed. See BUGS.md RV16.
    label: 'equal orders are reversed',
    queryPlugins: [{ name: 'a', order: 10 }, { name: 'b', order: 10 }, { name: 'c', order: 10 }],
  },
  {
    label: 'text functions are appended in plugin order',
    queryPlugins: [
      { name: 'late', order: 20, textValue: 'late text' },
      { name: 'early', order: 10, textValue: 'early text' },
    ],
  },
  {
    label: 'a plugin without a text function contributes nothing',
    queryPlugins: [{ name: 'quiet' }, { name: 'loud', textValue: 'loud text' }],
  },
  {
    label: 'transform rules follow the built in ones',
    queryPlugins: [
      { name: 'a', order: 10, transformRules: ['rule:c'] },
      { name: 'b', order: 20, transformRules: ['rule:d', 'rule:e'] },
    ],
  },
  {
    label: 'query preparers keep plugin order',
    queryPlugins: [
      { name: 'late', order: 20, prepare: true },
      { name: 'early', order: 10, prepare: true },
      { name: 'none', order: 15 },
    ],
  },
  {
    label: 'a plugin handler claims the error',
    queryPlugins: [{ name: 'handler', handler: true, handlerResult: true }],
  },
  {
    label: 'a declining handler falls through',
    queryPlugins: [{ name: 'handler', handler: true, handlerResult: false }],
  },
]

test('query executor composition matches the oracle', () => {
  for (const testCase of cases) {
    const request = { ...base, queryPlugins: testCase.queryPlugins }
    assertParity(`executor ${testCase.label}`, runGo(request), runOracle(request))
  }
})

test('the composed text keeps its separator without plugins', () => {
  const request = { ...base, queryPlugins: [] }
  const oracle = runOracle(request)
  // The separator is added even when no plugin contributes.
  assert.equal(oracle.text, 'entry text ')
  assertParity('bare text', runGo(request), oracle)
})

test('the context handler decides when no plugin claims the error', () => {
  const request = { ...base, contextHandler: true, queryPlugins: [{ name: 'h', handler: true, handlerResult: false }] }
  const oracle = runOracle(request)
  assert.equal(oracle.handled, true)
  assertParity('context handler', runGo(request), oracle)
})

/** Verifies a one-field perturbation is rejected by the shared comparator. */
test('query executor parity comparator has teeth', () => {
  const request = { ...base, queryPlugins: [{ name: 'a', order: 10 }] }
  const expected = runOracle(request)
  const perturbed = { ...expected, order: ['b'] }
  assert.throws(
    () => assertParity('perturbed executor', perturbed, expected),
    /perturbed executor parity mismatch/,
  )
})
