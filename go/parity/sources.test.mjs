import assert from 'node:assert/strict'
import { spawnSync } from 'node:child_process'
import { mkdtempSync, writeFileSync, mkdirSync } from 'node:fs'
import { tmpdir } from 'node:os'
import path from 'node:path'
import test from 'node:test'

import { assertParity } from './compare.mjs'

const parityBinary = process.env.PARITY_BIN
const oracleScript = new URL('./sources_oracle.mjs', import.meta.url).pathname

function runOracle(request) {
  const result = spawnSync(process.execPath, [oracleScript], {
    input: JSON.stringify(request),
    stdio: ['pipe', 'pipe', 'pipe', 'pipe'],
    maxBuffer: 64 * 1024 * 1024,
  })
  if (result.status !== 0) {
    throw new Error(`sources oracle failed: ${result.stderr?.toString()}`)
  }
  return JSON.parse(result.output[3].toString())
}

function runGo(request) {
  const result = spawnSync(parityBinary, ['server.sources'], {
    input: JSON.stringify(request),
    maxBuffer: 64 * 1024 * 1024,
  })
  if (result.status !== 0) {
    throw new Error(`parity binary failed: ${result.stderr.toString()}`)
  }
  return JSON.parse(result.stdout.toString())
}

// A real source directory so the found and not found paths are both covered.
const root = mkdtempSync(path.join(tmpdir(), 'sources-parity-'))
mkdirSync(path.join(root, 'sub'), { recursive: true })
writeFileSync(path.join(root, 'photo.jpg'), 'jpeg', 'utf-8')
writeFileSync(path.join(root, 'sub', 'nested.jpg'), 'jpeg', 'utf-8')

const sources = [
  { index: '/cfg/photos.idx', dir: root, downloadable: true },
  { index: '/cfg/offline.idx', dir: '/data/offline', downloadable: true, offline: true },
  { index: '/cfg/private.idx', dir: '/data/private' },
  { index: '/cfg/archive.tar.idx', dir: root, downloadable: true },
  { index: 'noext', dir: root, downloadable: true },
]

test('the sources listing matches the oracle', () => {
  const configurations = [
    sources,
    [],
    [{ index: '/cfg/a.idx', dir: '/a', downloadable: true, offline: true }],
    [{ index: '/cfg/a.idx', dir: '/a' }],
  ]
  for (const [index, configured] of configurations.entries()) {
    const request = { operation: 'listSources', sources: configured }
    assertParity(`listing ${index}`, runGo(request), runOracle(request))
  }
})

const requests = [
  { method: 'GET', path: '/photos/photo.jpg' },
  { method: 'GET', path: '/photos/sub/nested.jpg' },
  { method: 'GET', path: '/photos/missing.jpg' },
  { method: 'GET', path: '/photos/sub' },
  { method: 'GET', path: '/photos/' },
  { method: 'GET', path: '/photos' },
  { method: 'GET', path: '/unknown/photo.jpg' },
  { method: 'GET', path: '/offline/photo.jpg' },
  { method: 'GET', path: '/private/photo.jpg' },
  { method: 'GET', path: '/archive.tar/photo.jpg' },
  { method: 'GET', path: '/noext/photo.jpg' },
  { method: 'POST', path: '/photos/photo.jpg' },
  { method: 'DELETE', path: '/photos/photo.jpg' },
  // A resolved path outside the source directory is refused. See BUGS.md RV14.
  { method: 'GET', path: '/photos/../../../etc/passwd' },
  { method: 'GET', path: '/photos/..' },
  { method: 'GET', path: '/photos/sub/../photo.jpg' },
  { method: 'GET', path: '/photos/./photo.jpg' },
  // GET / is the listing route, which the listing test covers; the static
  // index handler is only reached for deeper paths.
]

test('source file resolution matches the oracle', () => {
  const results = []
  for (const entry of requests) {
    const request = { operation: 'resolveFile', sources, method: entry.method, path: entry.path }
    const oracle = runOracle(request)
    results.push(oracle)
    assertParity(`resolve ${entry.method} ${entry.path}`, runGo(request), oracle)
  }
  assert.ok(results.some(result => result.status == 200))
  assert.ok(results.some(result => result.status == 404))
  assert.ok(results.some(result => result.status == 405))
})

const rangeCases = [
  { label: 'no range header', range: undefined },
  { label: 'a leading range', range: 'bytes=0-1' },
  { label: 'a trailing range', range: 'bytes=2-' },
  { label: 'a suffix range', range: 'bytes=-2' },
  { label: 'the whole file', range: 'bytes=0-' },
  { label: 'a single byte', range: 'bytes=1-1' },
  { label: 'a range past the end', range: 'bytes=0-99' },
  { label: 'an unsatisfiable range', range: 'bytes=99-100' },
  { label: 'a malformed range', range: 'bytes=abc' },
  { label: 'an unsupported unit', range: 'items=0-1' },
]

test('byte range requests match the oracle', () => {
  for (const testCase of rangeCases) {
    const request = {
      operation: 'resolveFile',
      sources,
      method: 'GET',
      path: '/photos/photo.jpg',
      ...(testCase.range ? { range: testCase.range } : {}),
    }
    assertParity(`range ${testCase.label}`, runGo(request), runOracle(request))
  }
})

test('a partial response reports its range', () => {
  const request = {
    operation: 'resolveFile',
    sources,
    method: 'GET',
    path: '/photos/photo.jpg',
    range: 'bytes=1-2',
  }
  const oracle = runOracle(request)
  assert.equal(oracle.status, 206)
  assert.equal(oracle.body, 'pe')
  assert.equal(oracle.contentRange, 'bytes 1-2/4')
  assert.equal(oracle.acceptRanges, 'bytes')
  assertParity('partial response', runGo(request), oracle)
})

test('a resolved path outside the source directory is refused', () => {
  // Both sides must refuse, not merely agree: before the containment check
  // this resolved to a real file and was sent with status 200.
  for (const path of ['/photos/../../../etc/passwd', '/photos/..']) {
    const request = { operation: 'resolveFile', sources, method: 'GET', path }
    const oracle = runOracle(request)
    assert.equal(oracle.status, 404, `${path} was not refused`)
    assert.equal(oracle.body, '')
    assertParity(`traversal ${path}`, runGo(request), oracle)
  }
})

/** Verifies a one-field perturbation is rejected by the shared comparator. */
test('sources parity comparator has teeth', () => {
  const request = { operation: 'resolveFile', sources, method: 'GET', path: '/photos/photo.jpg' }
  const expected = runOracle(request)
  assert.equal(expected.status, 200)
  const perturbed = { ...expected, status: 404 }
  assert.throws(
    () => assertParity('perturbed resolve', perturbed, expected),
    /perturbed resolve parity mismatch/,
  )
})
