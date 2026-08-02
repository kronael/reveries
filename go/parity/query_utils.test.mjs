import assert from 'node:assert/strict'
import { spawnSync } from 'node:child_process'
import test from 'node:test'

import { assertParity } from './compare.mjs'

const parityBinary = process.env.PARITY_BIN
const oracleScript = new URL('./query_utils_oracle.mjs', import.meta.url).pathname

function runOracle(request) {
  const result = spawnSync(process.execPath, [oracleScript], {
    input: JSON.stringify(request),
    stdio: ['pipe', 'pipe', 'pipe', 'pipe'],
    maxBuffer: 16 * 1024 * 1024,
  })
  if (result.status !== 0) {
    throw new Error(`query utils oracle failed: ${result.stderr?.toString()}`)
  }
  return JSON.parse(result.output[3].toString())
}

function runGo(request) {
  const result = spawnSync(parityBinary, ['query.utils'], {
    input: JSON.stringify(request),
    maxBuffer: 16 * 1024 * 1024,
  })
  if (result.status !== 0) {
    throw new Error(`parity binary failed: ${result.stderr.toString()}`)
  }
  return JSON.parse(result.stdout.toString())
}

const request = {
  values: [
    'Hello', 'ALREADY LOWER', '', 'Grüße', 42, 0, -1, 1.5, true, false, null,
    ['a', 'B'], [], { a: 1 },
  ],
  dates: [
    '2026-01-02T03:04:05.000Z', '2026-01-02', '2026-01', '2026', '', 'not-a-date',
  ],
  dateKeys: ['year', 'month', 'day', 'hour', 'minute', 'unknown'],
  texts: [
    '42', '0', '-1', '1.5', '-1.5', '1.', '.5', 'abc', '', '2026',
    '2026-01', '2026-01-02', '2026-1-2', '20260102', '2026-01-02T03:04',
  ],
  paths: [
    'photos/holiday/beach.jpg', 'beach.jpg', '/beach.jpg', 'photos/',
    'archive.tar.gz', 'noextension', '.hidden', '', 'a/b/c.d/e',
  ],
}

test('the query filter utilities match the oracle', () => {
  const oracle = runOracle(request)
  const go = runGo(request)
  assertParity('lowered', go.lowered, oracle.lowered)
  assertParity('date fields', go.fields, oracle.fields)
  assertParity('matches', go.matches, oracle.matches)
  assertParity('paths', go.paths, oracle.paths)
})

test('a date field that is out of range reads as zero', () => {
  const oracle = runOracle({ ...request, dates: ['2026'], dateKeys: ['year', 'month'] })
  assert.equal(oracle.fields[0], 2026)
  // The year alone is too short for a month, so the slice is empty and
  // converts to zero rather than to not a number.
  assert.equal(oracle.fields[1], 0)
  assertParity('short date', runGo({ ...request, dates: ['2026'], dateKeys: ['year', 'month'] }).fields, oracle.fields)
})

test('a name without a dot reports itself as its extension', () => {
  const oracle = runOracle({ ...request, paths: ['noextension'] })
  // This differs from the extractor helper, which reports no extension.
  assert.equal(oracle.paths[0].ext, 'noextension')
  assertParity('extension', runGo({ ...request, paths: ['noextension'] }).paths, oracle.paths)
})

/** Verifies a one-field perturbation is rejected by the shared comparator. */
test('query utils parity comparator has teeth', () => {
  const expected = runOracle(request)
  const perturbed = structuredClone(expected)
  perturbed.lowered[0] = 'changed'
  assert.throws(
    () => assertParity('perturbed utils', perturbed.lowered, expected.lowered),
    /perturbed utils parity mismatch/,
  )
})
