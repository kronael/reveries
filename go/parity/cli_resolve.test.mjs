import assert from 'node:assert/strict'
import { spawnSync } from 'node:child_process'
import test from 'node:test'

import { assertParity } from './compare.mjs'

const parityBinary = process.env.PARITY_BIN
const oracleScript = new URL('./cli_resolve_oracle.mjs', import.meta.url).pathname

function runOracle(request) {
  const result = spawnSync(process.execPath, [oracleScript], {
    input: JSON.stringify(request),
    stdio: ['pipe', 'pipe', 'pipe', 'pipe'],
    maxBuffer: 16 * 1024 * 1024,
  })
  if (result.status !== 0) {
    throw new Error(`cli resolve oracle failed: ${result.stderr?.toString()}`)
  }
  return JSON.parse(result.output[3].toString())
}

function runGo(request) {
  const result = spawnSync(parityBinary, ['cli.resolve'], {
    input: JSON.stringify(request),
    maxBuffer: 16 * 1024 * 1024,
  })
  if (result.status !== 0) {
    throw new Error(`parity binary failed: ${result.stderr.toString()}`)
  }
  return JSON.parse(result.stdout.toString())
}

const env = { HOME: '/home/tester', GALLERY_CACHE_DIR: '/var/cache/gallery' }
const baseDir = '/srv/gallery'

const cases = [
  {
    label: 'a home reference',
    object: { baseDir: '~' },
    keys: ['baseDir'],
  },
  {
    label: 'a home reference inside a path',
    object: { dir: '~/photos' },
    keys: ['dir'],
  },
  {
    label: 'a relative path',
    object: { dir: './photos' },
    keys: ['dir'],
  },
  {
    label: 'a bare relative path',
    object: { dir: '.' },
    keys: ['dir'],
  },
  {
    label: 'a variable reference',
    object: { baseDir: '/base', configDir: '{baseDir}/.config' },
    keys: ['baseDir', 'configDir'],
  },
  {
    label: 'a variable with spaces',
    object: { baseDir: '/base', configDir: '{ baseDir }/.config' },
    keys: ['configDir'],
  },
  {
    label: 'an unknown variable',
    object: { dir: '{missing}/x' },
    keys: ['dir'],
  },
  {
    label: 'a dotted variable',
    object: { storage: { dir: '/store' }, target: '{storage.dir}/files' },
    keys: ['target'],
  },
  {
    label: 'a dotted key is resolved in place',
    object: { storage: { dir: '~/store' } },
    keys: ['storage.dir'],
  },
  {
    label: 'a basename function',
    object: { dir: '/photos/holiday', index: '{basename(dir)}.idx' },
    keys: ['index'],
  },
  {
    label: 'an unknown function',
    object: { dir: '/photos/holiday', index: '{dirname(dir)}.idx' },
    keys: ['index'],
  },
  {
    label: 'an environment variable wins over the object',
    object: { cacheDir: '/ignored' },
    keys: ['cacheDir'],
  },
  {
    label: 'a variable from the outer config',
    object: { file: '{cacheDir}/db' },
    config: { cacheDir: '/from-config' },
    keys: ['file'],
  },
  {
    label: 'a non string value is left alone',
    object: { count: 5 },
    keys: ['count'],
  },
  {
    label: 'a missing key is ignored',
    object: {},
    keys: ['missing'],
  },
  {
    label: 'several references in one value',
    object: { baseDir: '/base', name: 'gallery', file: '{baseDir}/{name}.db' },
    keys: ['file'],
  },
]

test('configuration resolution matches the oracle', () => {
  for (const testCase of cases) {
    const request = {
      object: testCase.object,
      keys: testCase.keys,
      config: testCase.config ?? {},
      baseDir,
      env,
    }
    assertParity(`resolve ${testCase.label}`, runGo(request), runOracle(request))
  }
})

test('a home reference expands to the environment home', () => {
  const request = { object: { dir: '~/photos' }, keys: ['dir'], config: {}, baseDir, env }
  const oracle = runOracle(request)
  assert.equal(oracle.object.dir, '/home/tester/photos')
  assertParity('home', runGo(request), oracle)
})

/** Verifies a one-field perturbation is rejected by the shared comparator. */
test('cli resolve parity comparator has teeth', () => {
  const request = { object: { dir: '~' }, keys: ['dir'], config: {}, baseDir, env }
  const expected = runOracle(request)
  const perturbed = { object: { dir: '/elsewhere' } }
  assert.throws(
    () => assertParity('perturbed resolve', perturbed, expected),
    /perturbed resolve parity mismatch/,
  )
})
