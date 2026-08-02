import assert from 'node:assert/strict'
import { spawnSync } from 'node:child_process'
import test from 'node:test'

import { assertParity } from './compare.mjs'
import { toWire } from './wire.mjs'

const parityBinary = process.env.PARITY_BIN

const oracleScript = new URL('./database_oracle.mjs', import.meta.url).pathname

function runOracle(request) {
  const result = spawnSync(process.execPath, [oracleScript], {
    input: JSON.stringify(request),
    stdio: ['pipe', 'pipe', 'pipe', 'pipe'],
    maxBuffer: 64 * 1024 * 1024,
  })
  if (result.status !== 0) {
    throw new Error(`database oracle failed: ${result.stderr?.toString()}`)
  }
  return JSON.parse(result.output[3].toString())
}

function runGo(request) {
  const result = spawnSync(parityBinary, ['database'], {
    input: JSON.stringify(request),
    maxBuffer: 64 * 1024 * 1024,
  })
  if (result.status !== 0) {
    throw new Error(`parity binary failed: ${result.stderr.toString()}`)
  }
  return JSON.parse(result.stdout.toString())
}

function assertBatchParity(label, requests) {
  const oracle = runOracle({ operation: 'batch', requests })
  const go = runGo({ operation: 'batch', requests })
  for (const [index, request] of requests.entries()) {
    assertParity(
      `${label} ${JSON.stringify(request).slice(0, 160)}`,
      go.results[index],
      oracle.results[index],
    )
  }
  return oracle.results
}

test('the database file type matches the oracle', () => {
  const request = { operation: 'fileType' }
  const oracle = runOracle(request)
  assert.equal(oracle.type, 'home-gallery/database@1.3.0')
  assertParity('database file type', runGo(request), oracle)
})

test('required migrations match the oracle for every base version', () => {
  const versions = [
    '1.0.0', '1.0', '1', '1.2.0', '1.2.9', '1.3.0', '1.3', '1.3.1',
    '1.4.0', '2.0.0', '0.9.0', '',
  ]
  const results = assertBatchParity(
    'migrations for',
    versions.map(baseVersion => ({ operation: 'migrationsFor', baseVersion })),
  )
  assert.ok(results.some(result => result.versions.length > 0))
  assert.ok(results.some(result => result.versions.length == 0))
})

const entry = extra => ({
  id: 'a'.repeat(40),
  type: 'image',
  date: '2026-01-02T03:04:05.000Z',
  files: [{ id: 'index', filename: 'photo.jpg' }],
  ...extra,
})

const migrateCases = [
  {
    label: 'an old database gains entry hashes',
    type: 'home-gallery/database@1.0',
    data: [entry(), entry({ id: 'b'.repeat(40) })],
  },
  {
    label: 'the applied event ids are excluded from the hash',
    type: 'home-gallery/database@1.0',
    data: [entry({ appliedEventIds: ['event-1', 'event-2'] })],
  },
  {
    label: 'an existing hash keeps its position and feeds the new one',
    type: 'home-gallery/database@1.0',
    data: [{ id: 'c'.repeat(40), hash: 'stale', type: 'image' }],
  },
  {
    label: 'a current database is left untouched',
    type: 'home-gallery/database@1.3.0',
    data: [entry()],
  },
  {
    label: 'a minor-only current version is left untouched',
    type: 'home-gallery/database@1.3',
    data: [entry()],
  },
  {
    label: 'a newer patch level is left untouched',
    type: 'home-gallery/database@1.3.5',
    data: [entry()],
  },
  {
    label: 'an empty database migrates its type',
    type: 'home-gallery/database@1.0',
    data: [],
  },
  {
    label: 'nested values keep their property order in the hash',
    type: 'home-gallery/database@1.0',
    data: [
      {
        zulu: 1,
        alpha: { beta: [1, 2, { gamma: 'x' }], delta: null },
        mike: true,
      },
    ],
  },
  {
    label: 'unicode values hash like the oracle',
    type: 'home-gallery/database@1.0',
    data: [{ id: 'd'.repeat(40), title: 'Grüße 😀 日本語' }],
  },
  {
    label: 'numeric edge values hash like the oracle',
    type: 'home-gallery/database@1.0',
    data: [{ id: 'e'.repeat(40), a: 0, b: -0, c: 1e21, d: 0.1, e: 9007199254740993 }],
  },
  {
    label: 'an incompatible type is rejected',
    type: 'home-gallery/database@2.0',
    data: [entry()],
  },
  {
    label: 'a foreign type is rejected',
    type: 'home-gallery/events@1.0',
    data: [entry()],
  },
  {
    label: 'a missing type is rejected',
    type: '',
    data: [entry()],
  },
]

test('database migration matches the oracle', () => {
  const results = assertBatchParity(
    'migrate',
    migrateCases.map(testCase => ({
      operation: 'migrate',
      type: testCase.type,
      data: testCase.data.map(toWire),
    })),
  )
  assert.ok(results.some(result => result.error))
  assert.ok(results.some(result => !result.error))
})

test('a migrated entry carries a stable hash', () => {
  const request = {
    operation: 'migrate',
    type: 'home-gallery/database@1.0',
    data: [toWire({ id: 'f'.repeat(40), type: 'image' })],
  }
  const oracle = runOracle(request)
  assert.equal(oracle.type, 'home-gallery/database@1.3.0')
  assert.match(oracle.entries[0], /"hash":"[0-9a-f]{40}"/)
  assertParity('migrated entry', runGo(request), oracle)
})

/** Verifies a one-field perturbation is rejected by the shared comparator. */
test('database parity comparator has teeth', () => {
  const request = {
    operation: 'migrate',
    type: 'home-gallery/database@1.0',
    data: [toWire({ id: 'g'.repeat(40) })],
  }
  const expected = runOracle(request)
  const perturbed = structuredClone(expected)
  perturbed.entries[0] = perturbed.entries[0].replace(/"hash":"./, '"hash":"0')
  assert.throws(
    () => assertParity('perturbed migration', perturbed, expected),
    /perturbed migration parity mismatch/,
  )
})
