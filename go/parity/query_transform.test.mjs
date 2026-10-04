import assert from 'node:assert/strict'
import { spawnSync } from 'node:child_process'
import test from 'node:test'

import { assertParity } from './compare.mjs'
import {
  anonymousAuth,
  closedPort,
  fixtureEntries,
  queryRows,
  repeatedRows,
  unknownKeyRows,
  userAuth,
  userRows,
} from './query_cases.mjs'

const parityBinary = process.env.PARITY_BIN
const oracleScript = new URL('./query_transform_oracle.mjs', import.meta.url).pathname

function runOracle(request) {
  const result = spawnSync(process.execPath, [oracleScript], {
    input: JSON.stringify(request),
    stdio: ['pipe', 'pipe', 'pipe', 'pipe'],
    maxBuffer: 64 * 1024 * 1024,
  })
  if (result.status !== 0) {
    throw new Error(`query transform oracle failed: ${result.stderr?.toString()}`)
  }
  return JSON.parse(result.output[3].toString())
}

function runGo(request) {
  const result = spawnSync(parityBinary, ['query.transform'], {
    input: JSON.stringify(request),
    maxBuffer: 64 * 1024 * 1024,
  })
  if (result.status !== 0) {
    throw new Error(`parity binary failed: ${result.stderr.toString()}`)
  }
  return JSON.parse(result.stdout.toString())
}

const queries = [
  ...queryRows(fixtureEntries()),
  ...unknownKeyRows,
  'boat   or   cat', 'a b c d', 'a or b or c', '(a and b) and (c and d)',
  'not not not boat', 'location:quebec year:2010', 'location in (a, b)',
  'geo:46.81 lat:2', 'm:11 d:21 H:13 M:14', 'street:main', 'y in [2000:2010]',
  'ratio = landscape', 'ratio != landscape', 'width in [100:200]',
  'a (b)', '(((a)))', 'a and (b or (c and d))', 'a or a or b or a',
  'b and a', 'a and b', '(a and b) or (b and a)',
  'tag:a tag:a', 'tag:a tag:A', 'order by date desc order',
]

test('the transformed query tree matches the oracle', () => {
  const request = { queries, apiServerUrl: closedPort }
  const oracle = runOracle(request)
  const go = runGo(request)
  queries.forEach((text, index) => {
    assertParity(`query ${JSON.stringify(text)}`, go.results[index], oracle.results[index])
  })
})

test('the user filter joins the tree the oracle builds for that user', () => {
  for (const auth of [userAuth, anonymousAuth]) {
    const request = { auth, queries: [...userRows, ...repeatedRows] }
    const oracle = runOracle(request)
    const go = runGo(request)
    request.queries.forEach((row, index) => {
      assertParity(`${JSON.stringify(row)}`, go.results[index], oracle.results[index])
    })
  }
  const request = { auth: userAuth, queries: [{ text: 'boat', user: 'agent' }] }
  assert.equal(runOracle(request).results[0].stringified, 'and(not(object = boat), boat)')
})

test('a duplicate term is removed whatever its position', () => {
  const request = { queries: ['boat boat', 'a b a'] }
  const oracle = runOracle(request)
  assert.equal(oracle.results[0].stringified, 'boat')
  assert.equal(oracle.results[1].stringified, 'and(a, b)')
  assertParity('duplicates', runGo(request), oracle)
})

/** Verifies a one-field perturbation is rejected by the shared comparator. */
test('query transform parity comparator has teeth', () => {
  const request = { queries: ['year:2010'] }
  const expected = runOracle(request)
  const perturbed = structuredClone(expected)
  perturbed.results[0].ast.value.op = '!='
  assert.throws(
    () => assertParity('perturbed tree', perturbed, expected),
    /perturbed tree parity mismatch/,
  )
})
