import assert from 'node:assert/strict'
import { spawnSync } from 'node:child_process'
import test from 'node:test'

import { assertParity } from './compare.mjs'

const parityBinary = process.env.PARITY_BIN
const oracleScript = new URL('./cli_defaults_oracle.mjs', import.meta.url).pathname

function runOracle(request) {
  const result = spawnSync(process.execPath, [oracleScript], {
    input: JSON.stringify(request),
    stdio: ['pipe', 'pipe', 'pipe', 'pipe'],
    maxBuffer: 16 * 1024 * 1024,
  })
  if (result.status !== 0) {
    throw new Error(`cli defaults oracle failed: ${result.stderr?.toString()}`)
  }
  return JSON.parse(result.output[3].toString())
}

function runGo(request) {
  const result = spawnSync(parityBinary, ['cli.defaults'], {
    input: JSON.stringify(request),
    maxBuffer: 16 * 1024 * 1024,
  })
  if (result.status !== 0) {
    throw new Error(`parity binary failed: ${result.stderr.toString()}`)
  }
  return JSON.parse(result.stdout.toString())
}

const env = {}
const withEnv = { GALLERY_BASE_DIR: '/srv/gallery', GALLERY_CONFIG_PREFIX: 'work-' }

const cases = [
  { label: 'an empty configuration', config: {} },
  { label: 'a configured base directory', config: { baseDir: '/custom' } },
  { label: 'sources as strings', config: { sources: ['/photos', '/videos'] } },
  { label: 'sources as objects', config: { sources: [{ dir: '/photos', offline: true }] } },
  { label: 'a source with an index', config: { sources: [{ dir: '/photos', index: '/custom.idx' }] } },
  { label: 'an empty source list', config: { sources: [] } },
  { label: 'a configured storage', config: { storage: { dir: '/custom/storage' } } },
  { label: 'a configured database', config: { database: { file: '/custom.db' } } },
  { label: 'a partial extractor', config: { extractor: { stream: { concurrent: 4 } } } },
  {
    label: 'an extractor with extra keys',
    config: { extractor: { useNative: ['ffmpeg'], image: { previewQuality: 90 } } },
  },
  { label: 'a configured api server', config: { extractor: { apiServer: { url: 'http://ml:8000' } } } },
  { label: 'a configured logger list', config: { logger: [{ type: 'console', level: 'warn' }] } },
  { label: 'a configured server', config: { server: { port: 8080 } } },
  { label: 'a plugin manager with a single dir', config: { pluginManager: { dirs: 'plugins' } } },
  { label: 'a plugin manager with lists', config: { pluginManager: { dirs: ['a', 'b'], disabled: ['x'] } } },
  {
    label: 'the shorthand auth users',
    config: { server: { auth: { users: [{ alice: 'secret' }], rules: [{ allow: '127/8' }] } } },
  },
  { label: 'a configured events file', config: { events: { file: '/custom-events.db' } } },
]

test('configuration defaults match the oracle', () => {
  for (const testCase of cases) {
    const request = { config: structuredClone(testCase.config), env }
    assertParity(`defaults ${testCase.label}`, runGo(request), runOracle(request))
  }
})

test('environment variables seed the base directories', () => {
  const request = { config: {}, env: withEnv }
  const oracle = runOracle(request)
  assert.equal(oracle.config.baseDir, '/srv/gallery')
  assert.equal(oracle.config.configPrefix, 'work-')
  assertParity('env defaults', runGo(request), oracle)
})

test('an empty configuration gains every section', () => {
  const request = { config: {}, env }
  const oracle = runOracle(request)
  assert.equal(oracle.config.baseDir, '~')
  assert.deepEqual(oracle.config.sources, [])
  assert.equal(oracle.config.extractor.image.previewQuality, 80)
  assert.deepEqual(oracle.config.pluginManager.dirs, ['plugins'])
  assert.equal(oracle.config.server.port, 3000)
  assertParity('empty config', runGo(request), oracle)
})

/** Verifies a one-field perturbation is rejected by the shared comparator. */
test('cli defaults parity comparator has teeth', () => {
  const request = { config: {}, env }
  const expected = runOracle(request)
  const perturbed = structuredClone(expected)
  perturbed.config.server.port = 9999
  assert.throws(
    () => assertParity('perturbed defaults', perturbed, expected),
    /perturbed defaults parity mismatch/,
  )
})
