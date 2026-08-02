import assert from 'node:assert/strict'
import { spawnSync } from 'node:child_process'
import test from 'node:test'

import { assertParity } from './compare.mjs'

const parityBinary = process.env.PARITY_BIN
const oracleScript = new URL('./cli_env_oracle.mjs', import.meta.url).pathname

function runOracle(request) {
  const result = spawnSync(process.execPath, [oracleScript], {
    input: JSON.stringify(request),
    stdio: ['pipe', 'pipe', 'pipe', 'pipe'],
    maxBuffer: 64 * 1024 * 1024,
  })
  if (result.status !== 0) {
    throw new Error(`cli oracle failed: ${result.stderr?.toString()}`)
  }
  return JSON.parse(result.output[3].toString())
}

function runGo(request) {
  const result = spawnSync(parityBinary, ['cli.env'], {
    input: JSON.stringify(request),
    maxBuffer: 64 * 1024 * 1024,
  })
  if (result.status !== 0) {
    throw new Error(`parity binary failed: ${result.stderr.toString()}`)
  }
  return JSON.parse(result.stdout.toString())
}

const keys = [
  'baseDir',
  'configDir',
  'configPrefix',
  'cacheDir',
  'plain',
  'ALLCAPS',
  'withNumber2',
  'a2b',
  'dashed-key',
  'dotted.key',
  'with space',
  '',
  'ümlaut',
  'aB',
  'camelCaseWithManyWords',
]

const env = {
  GALLERY_BASE_DIR: '/srv/gallery',
  GALLERY_CONFIG_DIR: '/etc/gallery',
  GALLERY_CONFIG_PREFIX: '',
  GALLERY_PLAIN: 'set',
  GALLERY_ALLCAPS: 'caps',
  GALLERY_A_B: 'ab',
  GALLERY_DASHED_KEY: 'dashed',
  GALLERY__: 'empty-key',
  GALLERY_A_B_MISSING: 'unused',
}

test('environment variable names match the oracle', () => {
  const requests = keys.map(key => ({ operation: 'resolveEnv', key, env }))
  const oracle = runOracle({ operation: 'batch', requests })
  const go = runGo({ operation: 'batch', requests })
  for (const [index, key] of keys.entries()) {
    assertParity(`resolveEnv ${JSON.stringify(key)}`, go.results[index], oracle.results[index])
  }
  assert.ok(oracle.results.some(result => result.name))
  assert.ok(oracle.results.some(result => result.name === false))
})

test('environment defaults match the oracle', () => {
  const configs = [
    { baseDir: '~', configDir: '{baseDir}/.config', configPrefix: '', cacheDir: '{baseDir}/.cache' },
    { plain: 'default', missing: 'kept' },
    { ALLCAPS: 'default' },
    { configPrefix: 'prefix-' },
    {},
  ]
  const requests = configs.map(config => ({
    operation: 'useEnvDefaults',
    keys: Object.keys(config),
    config,
    env,
  }))
  const oracle = runOracle({ operation: 'batch', requests })
  const go = runGo({ operation: 'batch', requests })
  for (const [index] of configs.entries()) {
    assertParity(`useEnvDefaults ${index}`, go.results[index], oracle.results[index])
  }
})

test('an empty variable falls back to the default', () => {
  const request = {
    operation: 'useEnvDefaults',
    keys: ['configPrefix'],
    config: { configPrefix: 'fallback' },
    env: { GALLERY_CONFIG_PREFIX: '' },
  }
  const oracle = runOracle(request)
  assert.deepEqual(oracle.config, [{ key: 'configPrefix', value: 'fallback' }])
  assertParity('empty variable', runGo(request), oracle)
})

/** Verifies a one-field perturbation is rejected by the shared comparator. */
test('cli parity comparator has teeth', () => {
  const request = { operation: 'resolveEnv', key: 'baseDir', env }
  const expected = runOracle(request)
  assert.equal(expected.name, 'GALLERY_BASE_DIR')
  const perturbed = { name: 'GALLERY_BASEDIR' }
  assert.throws(
    () => assertParity('perturbed name', perturbed, expected),
    /perturbed name parity mismatch/,
  )
})
