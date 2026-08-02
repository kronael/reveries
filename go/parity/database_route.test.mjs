import assert from 'node:assert/strict'
import { spawnSync } from 'node:child_process'
import test from 'node:test'

import { assertParity } from './compare.mjs'
import { toWire } from './wire.mjs'

const parityBinary = process.env.PARITY_BIN
const oracleScript = new URL('./database_route_oracle.mjs', import.meta.url).pathname

function runOracle(request) {
  const result = spawnSync(process.execPath, [oracleScript], {
    input: JSON.stringify(request),
    stdio: ['pipe', 'pipe', 'pipe', 'pipe'],
    maxBuffer: 16 * 1024 * 1024,
    timeout: 60000,
  })
  if (result.status !== 0) {
    throw new Error(`database route oracle failed: ${result.stderr?.toString()}`)
  }
  return JSON.parse(result.output[3].toString())
}

function runGo(request) {
  const result = spawnSync(parityBinary, ['server.database-route'], {
    input: JSON.stringify(request),
    maxBuffer: 16 * 1024 * 1024,
  })
  if (result.status !== 0) {
    throw new Error(`parity binary failed: ${result.stderr.toString()}`)
  }
  return JSON.parse(result.stdout.toString())
}

const entry = name => ({ id: name.repeat(40).slice(0, 40), type: 'image' })
const entries = ['a', 'b', 'c', 'd', 'e'].map(entry)

/**
 * The Go side is handed the database the route built, so the two compare how
 * the response body is constructed rather than how the file is read. The
 * creation stamp is written at build time and is normalised away.
 */
function compare(label, scenario) {
  const oracle = runOracle({ loaded: true, entries, ...scenario })
  const body = JSON.parse(oracle.body)

  const database = { type: body.type, created: body.created }
  const go = runGo({
    loaded: true,
    database: [toWire(database)],
    entries: entries.map(toWire),
    offset: scenario.offset ?? null,
    limit: scenario.limit ?? null,
  })

  const goBody = JSON.parse(go.body)
  assert.equal(go.status, oracle.status, `${label}: status`)
  assertParity(label, goBody, body)
}

test('an unloaded database answers with the same error', () => {
  const oracle = runOracle({ loaded: false })
  const go = runGo({ loaded: false })
  assert.equal(oracle.status, 404)
  assertParity('not loaded', go, oracle)
})

test('a whole database is sent when no page is asked for', () => {
  compare('whole database', {})
})

test('a paged request names its limit and offset', () => {
  compare('first page', { offset: '0', limit: '2' })
  compare('second page', { offset: '2', limit: '2' })
  compare('past the end', { offset: '10', limit: '2' })
  compare('limit only', { limit: '3' })
  compare('offset only', { offset: '1' })
  compare('unparsable limit', { limit: 'x' })
  compare('unparsable offset', { offset: 'x', limit: '2' })
  compare('negative offset', { offset: '-1', limit: '2' })
})

test('a limit below the floor is raised to it', () => {
  const oracle = runOracle({ loaded: true, entries, offset: '1', limit: '2' })
  const body = JSON.parse(oracle.body)
  assert.equal(body.type, 'home-gallery/database@1.3.0')
  assert.equal(body.offset, 1)
  // The floor is the smaller of ten and the database length, so a client
  // cannot ask for fewer entries than that. See BUGS.md RV20.
  assert.equal(body.limit, 5)
  assert.equal(body.data.length, 4)
  assert.deepEqual(Object.keys(body), ['type', 'limit', 'offset', 'created', 'data'])
})

/** Verifies a one-field perturbation is rejected by the shared comparator. */
test('database route parity comparator has teeth', () => {
  const oracle = runOracle({ loaded: false })
  const perturbed = { ...oracle, status: 200 }
  assert.throws(
    () => assertParity('perturbed route', perturbed, oracle),
    /perturbed route parity mismatch/,
  )
})
