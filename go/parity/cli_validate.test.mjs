import assert from 'node:assert/strict'
import { spawnSync } from 'node:child_process'
import { mkdtempSync, mkdirSync, writeFileSync } from 'node:fs'
import { tmpdir } from 'node:os'
import path from 'node:path'
import test from 'node:test'

import { assertParity } from './compare.mjs'

const parityBinary = process.env.PARITY_BIN
const oracleScript = new URL('./cli_validate_oracle.mjs', import.meta.url).pathname

function runOracle(request) {
  const result = spawnSync(process.execPath, [oracleScript], {
    input: JSON.stringify(request),
    stdio: ['pipe', 'pipe', 'pipe', 'pipe'],
    maxBuffer: 16 * 1024 * 1024,
  })
  if (result.status !== 0) {
    throw new Error(`cli validate oracle failed: ${result.stderr?.toString()}`)
  }
  return JSON.parse(result.output[3].toString())
}

function runGo(request) {
  const result = spawnSync(parityBinary, ['cli.validate'], {
    input: JSON.stringify(request),
    maxBuffer: 16 * 1024 * 1024,
  })
  if (result.status !== 0) {
    throw new Error(`parity binary failed: ${result.stderr.toString()}`)
  }
  return JSON.parse(result.stdout.toString())
}

const root = mkdtempSync(path.join(tmpdir(), 'validate-parity-'))
const photos = path.join(root, 'photos')
const other = path.join(root, 'other')
mkdirSync(photos, { recursive: true })
mkdirSync(other, { recursive: true })
const indexFile = path.join(root, 'photos.idx')
const otherIndex = path.join(root, 'other.idx')
writeFileSync(indexFile, '', 'utf-8')
writeFileSync(otherIndex, '', 'utf-8')
const missing = path.join(root, 'missing')
const notADirectory = path.join(root, 'file.txt')
writeFileSync(notADirectory, '', 'utf-8')

const cases = [
  { label: 'no sources key', config: {} },
  { label: 'an empty source list', config: { sources: [] } },
  {
    label: 'a valid online source',
    config: { sources: [{ dir: photos, index: indexFile }] },
  },
  {
    label: 'a missing online directory',
    config: { sources: [{ dir: missing, index: indexFile }] },
  },
  {
    label: 'an online directory that is a file',
    config: { sources: [{ dir: notADirectory, index: indexFile }] },
  },
  {
    label: 'a valid offline source',
    config: { sources: [{ dir: photos, index: indexFile, offline: true }] },
  },
  {
    label: 'an offline source without an index',
    config: { sources: [{ dir: photos, index: missing, offline: true }] },
  },
  {
    label: 'an offline index that is a directory',
    config: { sources: [{ dir: photos, index: photos, offline: true }] },
  },
  {
    label: 'duplicate index files',
    config: {
      sources: [
        { dir: photos, index: indexFile },
        { dir: other, index: indexFile },
      ],
    },
  },
  {
    label: 'distinct index files',
    config: {
      sources: [
        { dir: photos, index: indexFile },
        { dir: other, index: otherIndex },
      ],
    },
  },
  {
    label: 'an online and an offline source together',
    config: {
      sources: [
        { dir: photos, index: indexFile },
        { dir: other, index: otherIndex, offline: true },
      ],
    },
  },
]

test('configuration validation matches the oracle', () => {
  for (const testCase of cases) {
    const request = { config: testCase.config }
    assertParity(`validate ${testCase.label}`, runGo(request), runOracle(request))
  }
})

test('an empty source list only warns', () => {
  const oracle = runOracle({ config: { sources: [] } })
  assert.equal(oracle.error, null)
  assert.deepEqual(oracle.warnings, ['Sources list is empty'])
  assertParity('empty sources', runGo({ config: { sources: [] } }), oracle)
})

/** Verifies a one-field perturbation is rejected by the shared comparator. */
test('cli validate parity comparator has teeth', () => {
  const request = { config: { sources: [{ dir: photos, index: indexFile }] } }
  const expected = runOracle(request)
  const perturbed = { ...expected, error: 'other' }
  assert.throws(
    () => assertParity('perturbed validate', perturbed, expected),
    /perturbed validate parity mismatch/,
  )
})
