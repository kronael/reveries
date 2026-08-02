import assert from 'node:assert/strict'
import { spawnSync } from 'node:child_process'
import test from 'node:test'

import { assertParity } from './compare.mjs'

const parityBinary = process.env.PARITY_BIN
const oracleScript = new URL('./cli_config_oracle.mjs', import.meta.url).pathname

function runOracle(request) {
  const result = spawnSync(process.execPath, [oracleScript], {
    input: JSON.stringify(request),
    stdio: ['pipe', 'pipe', 'pipe', 'pipe'],
    maxBuffer: 16 * 1024 * 1024,
  })
  if (result.status !== 0) {
    throw new Error(`cli config oracle failed: ${result.stderr?.toString()}`)
  }
  return JSON.parse(result.output[3].toString())
}

function runGo(request) {
  const result = spawnSync(parityBinary, ['cli.resolve-config'], {
    input: JSON.stringify(request),
    maxBuffer: 16 * 1024 * 1024,
  })
  if (result.status !== 0) {
    throw new Error(`parity binary failed: ${result.stderr.toString()}`)
  }
  return JSON.parse(result.stdout.toString())
}

const env = { HOME: '/home/tester' }
const baseDir = '/srv/gallery'

const configs = [
  {
    label: 'a default shaped configuration',
    config: {
      baseDir: '~',
      configDir: '{baseDir}/.config/home-gallery',
      configPrefix: '',
      cacheDir: '{baseDir}/.cache/home-gallery',
      sources: [{ dir: '~/Pictures', index: '{configDir}/{configPrefix}{basename(dir)}.idx' }],
      storage: { dir: '{cacheDir}/storage' },
      database: { file: '{configDir}/{configPrefix}database.db' },
      events: { file: '{configDir}/{configPrefix}events.db' },
    },
  },
  {
    label: 'a configuration with a prefix',
    config: {
      baseDir: '~',
      configDir: '{baseDir}/.config',
      configPrefix: 'work-',
      cacheDir: '{baseDir}/.cache',
      sources: [{ dir: '/photos/work', index: '{configDir}/{configPrefix}{basename(dir)}.idx' }],
      database: { file: '{configDir}/{configPrefix}database.db' },
    },
  },
  {
    label: 'several sources',
    config: {
      baseDir: '/base',
      configDir: '{baseDir}/config',
      configPrefix: '',
      sources: [
        { dir: './one', index: '{configDir}/{basename(dir)}.idx' },
        { dir: '~/two', index: '{configDir}/{basename(dir)}.idx' },
      ],
    },
  },
  {
    label: 'server certificates and loggers',
    config: {
      baseDir: '/base',
      configDir: '{baseDir}/config',
      server: { key: '{configDir}/key.pem', cert: './cert.pem' },
      logger: [{ type: 'file', file: '{configDir}/gallery.log' }, { type: 'console' }],
    },
  },
  {
    label: 'no sources at all',
    config: { baseDir: '~', configDir: '{baseDir}/.config' },
  },
  {
    label: 'an empty source list',
    config: { baseDir: '~', sources: [] },
  },
  {
    label: 'an unresolvable reference',
    config: { baseDir: '/base', database: { file: '{missing}/db' } },
  },
]

test('whole configuration resolution matches the oracle', () => {
  for (const testCase of configs) {
    const request = { config: testCase.config, baseDir, env }
    assertParity(`config ${testCase.label}`, runGo(request), runOracle(request))
  }
})

test('a source index is built from the resolved config directory', () => {
  const request = {
    config: {
      baseDir: '~',
      configDir: '{baseDir}/.config/home-gallery',
      configPrefix: '',
      sources: [{ dir: '~/Pictures', index: '{configDir}/{configPrefix}{basename(dir)}.idx' }],
    },
    baseDir,
    env,
  }
  const oracle = runOracle(request)
  assert.equal(oracle.config.sources[0].dir, '/home/tester/Pictures')
  assert.equal(
    oracle.config.sources[0].index,
    '/home/tester/.config/home-gallery/Pictures.idx',
  )
  assertParity('source index', runGo(request), oracle)
})

/** Verifies a one-field perturbation is rejected by the shared comparator. */
test('cli config parity comparator has teeth', () => {
  const request = { config: { baseDir: '~' }, baseDir, env }
  const expected = runOracle(request)
  const perturbed = { config: { baseDir: '/elsewhere' } }
  assert.throws(
    () => assertParity('perturbed config', perturbed, expected),
    /perturbed config parity mismatch/,
  )
})
