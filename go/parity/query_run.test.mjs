import assert from 'node:assert/strict'
import { spawnSync } from 'node:child_process'
import test from 'node:test'

import { assertParity } from './compare.mjs'
import {
  anonymousAuth,
  closedPort,
  fixtureEntries,
  malformedEntries,
  queryRows,
  repeatedRows,
  unknownKeyMessage,
  unknownKeyRows,
  userAuth,
  userRows,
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
  const request = { entries, queries, apiServerUrl: closedPort }
  const oracle = runOracle(request)
  const go = runGo(request)
  queries.forEach((text, index) => {
    assertParity(`query ${JSON.stringify(text)}`, go.results[index], oracle.results[index])
  })
})

test('the queries select something and order something', () => {
  const oracle = runOracle({ entries, queries, apiServerUrl: closedPort })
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
  const request = { entries, queries: unknownKeyRows, apiServerUrl: closedPort }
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

test('a user filter selects what the oracle selects for that user', () => {
  for (const auth of [userAuth, anonymousAuth]) {
    const request = { entries, auth, queries: userRows }
    const oracle = runOracle(request)
    const go = runGo(request)
    userRows.forEach((row, index) => {
      assertParity(`${row.user} ${JSON.stringify(row.text)}`, go.results[index], oracle.results[index])
    })
  }
})

test('a user filter hides what it names from that user only', () => {
  const request = { entries, auth: userAuth, queries: userRows }
  const oracle = runOracle(request)
  const rows = (text, user) => {
    const index = userRows.findIndex(row => row.text == text && row.user == user)
    return oracle.results[index]
  }
  assert.ok(rows('object:boat', 'owner').ids.length > 0)
  assert.deepEqual(rows('object:boat', 'agent').ids, [])
  assert.equal(rows('', 'owner').ids.length, 16)
  const withBoat = runOracle({ entries, queries: ['object:boat'] }).results[0].ids
  assert.ok(withBoat.length > 0)
  assert.equal(rows('', 'agent').ids.length, 16 - withBoat.length)
  assert.ok(withBoat.every(id => !rows('', 'agent').ids.includes(id)))
  const publicIds = rows('', undefined).ids
  assert.ok(publicIds.length > 0 && publicIds.length < 16)
  assert.deepEqual(
    publicIds,
    runOracle({ entries, queries: ['year:2010'] }).results[0].ids,
  )
})

test('a repeated q fails to parse, as it does in the oracle', () => {
  const request = { entries, queries: repeatedRows }
  const oracle = runOracle(request)
  const go = runGo(request)
  assert.equal(
    oracle.results[0].error,
    "Failed to parse query 'a,b': TypeError: text?.trim is not a function",
  )
  repeatedRows.forEach((row, index) => {
    assertParity(`q ${row.values}`, go.results[index], oracle.results[index])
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
