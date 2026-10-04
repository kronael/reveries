import assert from 'node:assert/strict'
import { spawnSync } from 'node:child_process'
import test from 'node:test'

import { assertParity } from './compare.mjs'
import {
  fixtureEntries,
  malformedEntries,
  queryRows,
  unknownKeyMessage,
  unknownKeyRows,
} from './query_cases.mjs'

const parityBinary = process.env.PARITY_BIN
const oracleScript = new URL('./query_run_oracle.mjs', import.meta.url).pathname

function runOracle(request) {
  const result = spawnSync(process.execPath, [oracleScript], {
    input: JSON.stringify(request),
    stdio: ['pipe', 'pipe', 'pipe', 'pipe'],
    maxBuffer: 64 * 1024 * 1024,
  })
  if (result.status !== 0) {
    throw new Error(`query run oracle failed: ${result.stderr?.toString()}`)
  }
  return JSON.parse(result.output[3].toString())
}

function runGo(request) {
  const result = spawnSync(parityBinary, ['query.run'], {
    input: JSON.stringify(request),
    maxBuffer: 64 * 1024 * 1024,
  })
  if (result.status !== 0) {
    throw new Error(`parity binary failed: ${result.stderr.toString()}`)
  }
  return JSON.parse(result.stdout.toString())
}

const entries = fixtureEntries()
const queries = queryRows(entries)

test('every query selects the entries the oracle selects, in its order', () => {
  const request = { entries, queries }
  const oracle = runOracle(request)
  const go = runGo(request)
  queries.forEach((text, index) => {
    assertParity(`query ${JSON.stringify(text)}`, go.results[index], oracle.results[index])
  })
})

test('the queries select something and order something', () => {
  const oracle = runOracle({ entries, queries })
  const ids = text => oracle.results[queries.indexOf(text)].ids
  assert.equal(ids('').length, 16)
  assert.equal(ids('object:dog').length, 1)
  assert.equal(ids('order by updated')[0], entries.find(entry => entry.updated?.startsWith('2026-10-01')).id)
  assert.notDeepEqual(ids('order by updated'), ids('order by date'))
  assert.ok(ids('order by width').length == 16)
})

// The oracle matches every entry for a comparison nothing serves. The Go
// server answers it with an error instead, so a typo or a plugin that did not
// load cannot pass for a full-library match.
test('a comparison nothing serves is refused where the oracle matches everything', () => {
  const request = { entries, queries: unknownKeyRows }
  const oracle = runOracle(request)
  const go = runGo(request)
  unknownKeyRows.forEach((text, index) => {
    assert.equal(oracle.results[index].ids.length, entries.length, `oracle ${text}`)
    assert.deepEqual(
      go.results[index],
      { error: unknownKeyMessage(text) },
      `Go ${text}`,
    )
  })
})

test('the entry text matches the oracle, and throws where the oracle throws', () => {
  const request = { operation: 'stringifyEntry', entries: [...entries, ...malformedEntries] }
  const oracle = runOracle(request)
  const go = runGo(request)
  assertParity('entry text', go.results, oracle.results)
  assert.ok(oracle.results.some(result => result.throws))
  assert.ok(oracle.results.some(result => typeof result.stringified == 'string'))
})

/** Verifies a one-id perturbation is rejected by the shared comparator. */
test('query run parity comparator has teeth', () => {
  const request = { entries, queries: ['object:dog'] }
  const expected = runOracle(request)
  const perturbed = structuredClone(expected)
  perturbed.results[0].ids = [entries[0].id]
  assert.throws(
    () => assertParity('perturbed ids', perturbed, expected),
    /perturbed ids parity mismatch/,
  )
})
