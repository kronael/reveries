import assert from 'node:assert/strict'
import { spawnSync } from 'node:child_process'
import test from 'node:test'

import { assertParity } from './compare.mjs'

const parityBinary = process.env.PARITY_BIN
const oracleScript = new URL('./cli_map_oracle.mjs', import.meta.url).pathname

function runOracle(request) {
  const result = spawnSync(process.execPath, [oracleScript], {
    input: JSON.stringify(request),
    stdio: ['pipe', 'pipe', 'pipe', 'pipe'],
    maxBuffer: 16 * 1024 * 1024,
  })
  if (result.status !== 0) {
    throw new Error(`cli map oracle failed: ${result.stderr?.toString()}`)
  }
  return JSON.parse(result.output[3].toString())
}

function runGo(request) {
  const result = spawnSync(parityBinary, ['cli.map'], {
    input: JSON.stringify(request),
    maxBuffer: 16 * 1024 * 1024,
  })
  if (result.status !== 0) {
    throw new Error(`parity binary failed: ${result.stderr.toString()}`)
  }
  return JSON.parse(result.stdout.toString())
}

const userMappings = [
  { path: 'server.auth.users', keyName: 'username', valueName: 'password' },
  { path: 'server.auth.rules', keyName: 'type', valueName: 'value' },
]

const mapCases = [
  { label: 'the shorthand user form', config: { server: { auth: { users: [{ alice: 'secret' }] } } } },
  {
    label: 'several shorthand users',
    config: { server: { auth: { users: [{ alice: 'a' }, { bob: 'b' }] } } },
  },
  {
    label: 'an already expanded user',
    config: { server: { auth: { users: [{ username: 'alice', password: 'a' }] } } },
  },
  {
    label: 'the shorthand rule form',
    config: { server: { auth: { rules: [{ allow: '127/8' }] } } },
  },
  { label: 'a missing auth section', config: { server: {} } },
  { label: 'a missing server section', config: {} },
  { label: 'an empty user list', config: { server: { auth: { users: [] } } } },
  {
    // The mapper itself is re-implemented in the harness because the defaults
    // module does not export it; mapConfig's dispatch is the real function.
    label: 'a non list value is mapped directly',
    config: { server: { auth: { users: { alice: 'secret' } } } },
  },
  {
    label: 'both mappings at once',
    config: {
      server: { auth: { users: [{ alice: 'a' }], rules: [{ deny: 'all' }] } },
    },
  },
]

test('configuration mapping matches the oracle', () => {
  for (const testCase of mapCases) {
    const request = { operation: 'mapConfig', config: testCase.config, mappings: userMappings }
    assertParity(`map ${testCase.label}`, runGo(request), runOracle(request))
  }
})

const pathCases = [
  { config: {}, paths: ['a'] },
  { config: { a: 1 }, paths: ['a'] },
  { config: { a: { b: 1 } }, paths: ['a.b'] },
  { config: { a: {} }, paths: ['a.b'] },
  { config: { a: { b: 1 } }, paths: ['a.b', 'a.c', 'd'] },
  { config: { a: null }, paths: ['a'] },
  { config: { a: 0 }, paths: ['a'] },
  { config: { a: '' }, paths: ['a'] },
  { config: { a: false }, paths: ['a'] },
  { config: {}, paths: [] },
]

test('missing path detection matches the oracle', () => {
  for (const testCase of pathCases) {
    const request = { operation: 'missingPaths', config: testCase.config, paths: testCase.paths }
    assertParity(`missing ${JSON.stringify(testCase)}`, runGo(request), runOracle(request))
  }
})

test('path validation matches the oracle', () => {
  for (const testCase of pathCases) {
    const request = { operation: 'validatePaths', config: testCase.config, paths: testCase.paths }
    assertParity(`validate ${JSON.stringify(testCase)}`, runGo(request), runOracle(request))
  }
})

test('a missing path is named in the error', () => {
  const request = { operation: 'validatePaths', config: { a: { b: 1 } }, paths: ['a.c', 'd'] }
  const oracle = runOracle(request)
  assert.equal(oracle.error, 'Missing config paths a.c, d')
  assertParity('missing names', runGo(request), oracle)
})

const argvCases = [
  {
    label: 'a plain path mapping',
    args: { storage: '/store' },
    argv: [{ arg: 'storage', path: 'storage.dir' }],
    config: {},
  },
  {
    label: 'an absent argument leaves the configuration alone',
    args: {},
    argv: [{ arg: 'storage', path: 'storage.dir' }],
    config: { storage: { dir: '/configured' } },
  },
  {
    label: 'an argument replaces a configured value',
    args: { storage: '/from-args' },
    argv: [{ arg: 'storage', path: 'storage.dir' }],
    config: { storage: { dir: '/configured' } },
  },
  {
    label: 'intermediate objects are created',
    args: { database: '/db' },
    argv: [{ arg: 'database', path: 'a.b.c.file' }],
    config: {},
  },
  {
    label: 'an add mapping appends to a list',
    args: { index: ['b'] },
    argv: [{ arg: 'index', path: 'fileIndex.files', type: 'add' }],
    config: { fileIndex: { files: ['a'] } },
  },
  {
    label: 'an add mapping replaces a non list',
    args: { index: 'b' },
    argv: [{ arg: 'index', path: 'fileIndex.files', type: 'add' }],
    config: { fileIndex: { files: 'a' } },
  },
  {
    label: 'an add mapping starts a new list',
    args: { index: 'b' },
    argv: [{ arg: 'index', path: 'fileIndex.files', type: 'add' }],
    config: {},
  },
  {
    label: 'several mappings are applied in order',
    args: { storage: '/store', database: '/db' },
    argv: [
      { arg: 'storage', path: 'storage.dir' },
      { arg: 'database', path: 'database.file' },
    ],
    config: {},
  },
  {
    label: 'a null argument is still written',
    args: { storage: null },
    argv: [{ arg: 'storage', path: 'storage.dir' }],
    config: { storage: { dir: '/configured' } },
  },
  {
    label: 'a false argument is written',
    args: { flag: false },
    argv: [{ arg: 'flag', path: 'server.openBrowser' }],
    config: {},
  },
]

test('argument mapping matches the oracle', () => {
  for (const testCase of argvCases) {
    const request = {
      operation: 'mapArgs',
      args: testCase.args,
      argv: testCase.argv,
      config: structuredClone(testCase.config),
    }
    assertParity(`mapArgs ${testCase.label}`, runGo(request), runOracle(request))
  }
})

/** Verifies a one-field perturbation is rejected by the shared comparator. */
test('cli map parity comparator has teeth', () => {
  const request = { operation: 'missingPaths', config: {}, paths: ['a'] }
  const expected = runOracle(request)
  const perturbed = { missing: [] }
  assert.throws(
    () => assertParity('perturbed map', perturbed, expected),
    /perturbed map parity mismatch/,
  )
})
