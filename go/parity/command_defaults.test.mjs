import assert from 'node:assert/strict'
import { spawnSync } from 'node:child_process'
import test from 'node:test'

import { assertParity } from './compare.mjs'

const parityBinary = process.env.PARITY_BIN
const oracleScript = new URL('./command_defaults_oracle.mjs', import.meta.url).pathname

function runOracle(request) {
  const result = spawnSync(process.execPath, [oracleScript], {
    input: JSON.stringify(request),
    stdio: ['pipe', 'pipe', 'pipe', 'pipe'],
    maxBuffer: 16 * 1024 * 1024,
  })
  if (result.status !== 0) {
    throw new Error(`command defaults oracle failed: ${result.stderr?.toString()}`)
  }
  return JSON.parse(result.output[3].toString())
}

function runGo(request) {
  const result = spawnSync(parityBinary, ['cli.command-defaults'], {
    input: JSON.stringify(request),
    maxBuffer: 16 * 1024 * 1024,
  })
  if (result.status !== 0) {
    throw new Error(`parity binary failed: ${result.stderr.toString()}`)
  }
  return JSON.parse(result.stdout.toString())
}

const updated = '2026-01-02T03:04:05.000Z'
const source = (index, offline) => ({ dir: `/photos/${index}`, index: `/cfg/${index}.idx`, offline })

const databaseCases = [
  { label: 'no sources at all', config: {} },
  {
    label: 'online sources only',
    config: { sources: [source('a', false), source('b', false)] },
  },
  {
    // A journal describes a change to sources that are online.
    label: 'an offline source without a journal',
    config: { sources: [source('a', false), source('b', true)] },
  },
  {
    label: 'an offline source with a journal',
    config: { sources: [source('a', false), source('b', true)], fileIndex: { journal: 'j1' } },
  },
  {
    label: 'a configured index list wins',
    config: { sources: [source('a', false)], fileIndex: { files: ['/custom.idx'] } },
  },
  {
    label: 'a configured database section wins',
    config: { sources: [], database: { file: '/custom.db', supportedTypes: ['image'] } },
  },
  {
    label: 'configured plugins follow the base ones',
    config: { sources: [], pluginManager: { plugins: ['/custom-plugin.js'], dirs: ['plugins'] } },
  },
  { label: 'an empty source list', config: { sources: [] } },
]

test('the database defaults match the oracle', () => {
  for (const testCase of databaseCases) {
    const request = {
      command: 'database',
      config: structuredClone(testCase.config),
      basePluginFiles: ['/base-plugin.js'],
      updated,
    }
    assertParity(`database defaults ${testCase.label}`, runGo(request), runOracle(request))
  }
})

const storageCases = [
  { label: 'no sources at all', config: {} },
  { label: 'sources without an index list', config: { sources: [source('a'), source('b')] } },
  {
    label: 'a configured index list is left alone',
    config: { sources: [source('a')], fileIndex: { files: ['/custom.idx'] } },
  },
  {
    // An empty list is still a list, so it is kept.
    label: 'an empty configured index list',
    config: { sources: [source('a')], fileIndex: { files: [] } },
  },
  { label: 'an empty source list', config: { sources: [] } },
]

test('the storage defaults match the oracle', () => {
  for (const testCase of storageCases) {
    const request = { command: 'storage', config: structuredClone(testCase.config) }
    assertParity(`storage defaults ${testCase.label}`, runGo(request), runOracle(request))
  }
})

test('an offline source is skipped only when a journal is set', () => {
  const config = { sources: [source('a', false), source('b', true)], fileIndex: { journal: 'j1' } }
  const oracle = runOracle({
    command: 'database',
    config: structuredClone(config),
    basePluginFiles: [],
    updated,
  })
  assert.deepEqual(oracle.config.fileIndex.files, ['/cfg/a.idx'])
  assertParity(
    'journalled build',
    runGo({ command: 'database', config: structuredClone(config), basePluginFiles: [], updated }),
    oracle,
  )
})

/** Verifies a one-field perturbation is rejected by the shared comparator. */
test('command defaults parity comparator has teeth', () => {
  const request = { command: 'storage', config: { sources: [source('a')] } }
  const expected = runOracle(request)
  const perturbed = structuredClone(expected)
  perturbed.config.fileIndex.files = ['/other.idx']
  assert.throws(
    () => assertParity('perturbed defaults', perturbed, expected),
    /perturbed defaults parity mismatch/,
  )
})

const commandCases = [
  // The extractor always leaves an offline source out and creates its own
  // object for the command line only options.
  { command: 'extractor', config: { sources: [source('a'), source('b', true)] }, pluginFiles: ['/p/e.js'] },
  { command: 'extractor', config: {}, pluginFiles: [] },
  { command: 'extractor', config: { fileIndex: { files: ['/kept.idx'] }, sources: [source('a')] }, pluginFiles: [] },
  { command: 'extractor', config: { extractor: { useNative: ['x'] } }, pluginFiles: [] },
  { command: 'extractor', config: { pluginManager: { plugins: ['/cfg/p.js'] } }, pluginFiles: ['/p/e.js'] },
  // An older configuration wrote the api server as a plain url.
  { command: 'extractor', config: { extractor: { apiServer: 'http://ml:3001' } }, pluginFiles: [] },
  { command: 'extractor', config: { extractor: { apiServer: { url: 'http://ml:3001' } } }, pluginFiles: [] },
  {
    command: 'extractor',
    config: { extractor: { geoAddressLanguage: 'de', geoReverse: { url: 'http://geo' } } },
    pluginFiles: [],
  },
  // The server only prepends its plugin files.
  { command: 'server', config: {}, pluginFiles: ['/p/s.js'] },
  { command: 'server', config: { pluginManager: { plugins: ['/cfg/p.js'], dirs: ['/d'] } }, pluginFiles: ['/p/s.js'] },
  // The meta export takes its indices from the online sources.
  { command: 'export', config: { sources: [source('a'), source('b', true)] } },
  { command: 'export', config: {} },
  { command: 'export', config: { fileIndex: { files: ['/kept.idx'] }, sources: [source('a')] } },
  // Fetch creates its remote object.
  { command: 'fetch', config: {} },
  { command: 'fetch', config: { remote: { url: 'http://remote' } } },
  // Creating a plugin falls back to the first configured plugin directory.
  { command: 'plugin', config: { createPlugin: {}, pluginManager: { dirs: ['/plugins/dir'] } } },
  { command: 'plugin', config: { createPlugin: { baseDir: '/kept' } } },
  { command: 'plugin', config: { createPlugin: { modules: ['query'] }, pluginManager: { dirs: ['/d'] } } },
  { command: 'plugin', config: { createPlugin: { modules: [] }, pluginManager: { dirs: ['/d'] } } },
  // Without a configured directory the base directory is resolved against the
  // working directory, which both sides share.
  { command: 'plugin', config: { createPlugin: {} } },
  { command: 'plugin', config: { createPlugin: {}, pluginManager: { dirs: [] } } },
]

test('the command defaults match the oracle', () => {
  const request = { cases: structuredClone(commandCases) }
  assertParity(
    'command defaults',
    runGo(structuredClone(request)),
    runOracle(structuredClone(request)),
  )
})
