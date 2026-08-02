import assert from 'node:assert/strict'
import { spawnSync } from 'node:child_process'
import test from 'node:test'

import { assertParity } from './compare.mjs'

const parityBinary = process.env.PARITY_BIN
const oracleScript = new URL('./query_cache_oracle.mjs', import.meta.url).pathname

function runOracle(request) {
  const result = spawnSync(process.execPath, [oracleScript], {
    input: JSON.stringify(request),
    stdio: ['pipe', 'pipe', 'pipe', 'pipe'],
    maxBuffer: 64 * 1024 * 1024,
  })
  if (result.status !== 0) {
    throw new Error(`query cache oracle failed: ${result.stderr?.toString()}`)
  }
  return JSON.parse(result.output[3].toString())
}

function runGo(request) {
  const result = spawnSync(parityBinary, ['server.query-cache'], {
    input: JSON.stringify(request),
    maxBuffer: 64 * 1024 * 1024,
  })
  if (result.status !== 0) {
    throw new Error(`parity binary failed: ${result.stderr.toString()}`)
  }
  return JSON.parse(result.stdout.toString())
}

const text = entry => ({ kind: 'text', entry })
const serverEvent = action => ({ kind: 'serverEvent', action })
const databaseEvent = (action, entries) => ({ kind: 'databaseEvent', action, entries })

const scenarios = [
  {
    label: 'a repeated lookup is served from the cache',
    steps: [text(0), text(0), text(0)],
  },
  {
    label: 'distinct entries are cached separately',
    steps: [text(0), text(1), text(0), text(1)],
  },
  {
    label: 'a database reload clears everything',
    steps: [text(0), text(1), serverEvent('databaseReloaded'), text(0), text(1)],
  },
  {
    label: 'an unrelated server event keeps the cache',
    steps: [text(0), serverEvent('somethingElse'), text(0)],
  },
  {
    label: 'an updated entry is recomputed',
    steps: [text(0), text(1), databaseEvent('updateEntries', [0]), text(0), text(1)],
  },
  {
    label: 'updating an uncached entry logs nothing',
    steps: [text(0), databaseEvent('updateEntries', [1]), text(0)],
  },
  {
    label: 'updating several entries reports the count',
    steps: [
      text(0), text(1), text(2),
      databaseEvent('updateEntries', [0, 1]),
      text(0), text(1), text(2),
    ],
  },
  {
    label: 'an unrelated database event keeps the cache',
    steps: [text(0), databaseEvent('somethingElse', [0]), text(0)],
  },
  {
    label: 'an update event without entries is ignored',
    steps: [text(0), databaseEvent('updateEntries', []), text(0)],
  },
]

test('the query text cache matches the oracle', () => {
  const requests = scenarios.map(scenario => ({
    operation: 'queryTextCache',
    contextType: 'serverContext',
    entries: ['a', 'b', 'c'],
    steps: scenario.steps,
  }))
  const oracle = runOracle({ operation: 'batch', requests })
  const go = runGo({ operation: 'batch', requests })
  for (const [index, scenario] of scenarios.entries()) {
    assertParity(`query cache ${scenario.label}`, go.results[index], oracle.results[index])
  }
})

test('the cache registers only for server and cli contexts', () => {
  for (const contextType of ['serverContext', 'cliContext', 'browserContext', '']) {
    const request = {
      operation: 'queryTextCache',
      contextType,
      entries: ['a'],
      steps: [text(0), text(0)],
    }
    const oracle = runOracle(request)
    assert.equal(oracle.registered, contextType == 'serverContext' || contextType == 'cliContext')
    assertParity(`context ${contextType}`, runGo(request), oracle)
  }
})

test('a cached lookup calls the text function once', () => {
  const request = {
    operation: 'queryTextCache',
    contextType: 'serverContext',
    entries: ['a'],
    steps: [text(0), text(0), text(0)],
  }
  const oracle = runOracle(request)
  assert.equal(oracle.calls, 1)
  assert.deepEqual(oracle.texts, ['text:a:1', 'text:a:1', 'text:a:1'])
  assertParity('single call', runGo(request), oracle)
})

/** Verifies a one-field perturbation is rejected by the shared comparator. */
test('query cache parity comparator has teeth', () => {
  const request = {
    operation: 'queryTextCache',
    contextType: 'serverContext',
    entries: ['a'],
    steps: [text(0), text(0)],
  }
  const expected = runOracle(request)
  const perturbed = structuredClone(expected)
  perturbed.calls = 2
  assert.throws(
    () => assertParity('perturbed cache', perturbed, expected),
    /perturbed cache parity mismatch/,
  )
})
