import assert from 'node:assert/strict'
import { spawnSync } from 'node:child_process'
import test from 'node:test'

import { assertParity } from './compare.mjs'

const parityBinary = process.env.PARITY_BIN

const oracleScript = new URL('./plugins_oracle.mjs', import.meta.url).pathname

function runOracle(request) {
  const result = spawnSync(process.execPath, [oracleScript], {
    input: JSON.stringify(request),
    stdio: ['pipe', 'pipe', 'pipe', 'pipe'],
    maxBuffer: 64 * 1024 * 1024,
  })
  if (result.status !== 0) {
    throw new Error(`plugin oracle failed: ${result.stderr?.toString()}`)
  }
  return JSON.parse(result.output[3].toString())
}

function runGo(request) {
  const result = spawnSync(parityBinary, ['plugins'], {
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
  assert.equal(oracle.results.length, requests.length)
  assert.equal(go.results.length, requests.length)
  for (const [index, request] of requests.entries()) {
    assertParity(
      `${label} ${JSON.stringify(request).slice(0, 160)}`,
      go.results[index],
      oracle.results[index],
    )
  }
  return oracle.results
}

const fn = { __fn: true }

const versions = [
  '', '1', '1.2', '1.2.3', 'v1.2', '1.2.3-beta', '01.02.03', '1.2.3.4',
  '1.', '.1', 'abc', '0.0.0', '2.0.0', '1.3.0', '1.2.9', '9007199254740993.1.1',
  '1e3', '00', '1.2.3+build', ' 1.2', '10.0.0', '0.9.9',
]

test('plugin semver parses like the oracle', () => {
  assertBatchParity(
    'semver inspect',
    versions.map(version => ({ operation: 'semver.inspect', version })),
  )
})

test('plugin semver matching agrees on every version pair', () => {
  const requests = []
  for (const version of versions) {
    for (const other of versions) {
      requests.push({ operation: 'semver.matches', version, other })
    }
  }
  const results = assertBatchParity('semver matches', requests)
  assert.equal(results.length, versions.length * versions.length)
  assert.ok(results.some(result => result.matches))
  assert.ok(results.some(result => !result.matches))
})

const context = (name, version, requires) => {
  const plugin = { name, version }
  if (requires) plugin.requires = requires
  return plugin
}

const resolveCases = [
  [],
  [context('a', '1.0.0'), context('b', '1.0.0')],
  [context('a', '1.0.0', ['b']), context('b', '1.0.0')],
  [context('a', '1.0.0', ['b']), context('b', '1.0.0', ['c']), context('c', '1.0.0')],
  [context('a', '1.0.0', ['zzz'])],
  [context('a', '1.0.0', ['b']), context('b', '1.0.0', ['a'])],
  [context('a', '1.0.0', ['a'])],
  [context('a', '1.0.0', ['b@1.0']), context('b', '1.2.3')],
  [context('a', '1.0.0', ['b@2.0']), context('b', '1.2.3')],
  [context('a', '1.0.0', ['b@1.2.9']), context('b', '1.2.3')],
  [context('a', '1.0.0', ['b@1.2.1']), context('b', '1.2.3')],
  [context('a', '1.0.0', ['@scope/b']), context('@scope/b', '1.0.0')],
  [context('a', '1.0.0', ['']), context('b', '1.0.0')],
  [context('a', '1.0.0', ['b@1@2']), context('b', '1.5.0')],
  [context('a', '1.0.0', ['c']), context('b', '1.0.0', ['a']), context('c', '1.0.0')],
  [context('a', '1.0.0'), context('b', '1.0.0', ['zzz']), context('c', '1.0.0', ['a'])],
  [context('a', '1.0.0', ['b', 'b']), context('b', '1.0.0')],
  [context('a', '1.0.0', ['b', 'c']), context('b', '1.0.0', ['c']), context('c', '1.0.0')],
  [context('a', '1.0.0', ['b']), context('b', '1.0.0'), context('c', '1.0.0', ['zzz'])],
  [context('c', '1.0.0', ['a', 'b']), context('b', '1.0.0', ['a']), context('a', '1.0.0')],
  [context('a', '1.0.0', ['b@abc']), context('b', '1.0.0')],
  [context('a', '1.0.0', ['b@']), context('b', '1.0.0')],
  [context('d', '1.0.0', ['c']), context('c', '1.0.0', ['b']), context('b', '1.0.0', ['a']), context('a', '1.0.0')],
  [context('a', '2.0.0', ['b@1']), context('b', '2.0.0')],
]

test('plugin dependency resolution matches the oracle order and errors', () => {
  assertBatchParity(
    'resolve',
    resolveCases.map(plugins => ({ operation: 'resolve', plugins })),
  )
})

test('plugin dependency resolution skips unresolvable plugins like the oracle', () => {
  const results = assertBatchParity(
    'resolveValid',
    resolveCases.map(plugins => ({ operation: 'resolveValid', plugins })),
  )
  assert.ok(results.some(result => result.logs.length > 0))
})

const packageCases = [
  { main: 'lib/main.js' },
  { exports: './e.js', main: 'm.js' },
  { exports: { module: './m.js' }, main: 'm2.js' },
  { exports: { node: './n.js' } },
  { exports: { node: { module: './nm.js' } } },
  { exports: { '.': { module: './dm.js' } } },
  { exports: { '.': { node: './dn.js' } } },
  { exports: { '.': { node: { module: './dnm.js' } } } },
  { browser: './b.js' },
  { exports: { browser: './eb.js' } },
  { exports: { '.': { browser: './dbb.js' } } },
  { version: '1' },
  { exports: null, main: './m.js' },
  { exports: ['./a.js'], main: './m.js' },
  { main: 5 },
  { main: '' },
  { exports: { node: './n.js', browser: './b.js', '.': { node: './dn.js', browser: './db.js' } } },
  { exports: { node: { module: './nm.js', other: './o.js' } }, main: './m.js' },
  { exports: { '.': 'string-entry' }, main: './m.js' },
  { exports: { node: false }, main: './m.js' },
  { exports: { node: 0 }, main: './m.js' },
  { exports: { module: null, node: './n.js' } },
  { main: null },
  { main: true },
  {},
]

test('package entry resolution matches the oracle', () => {
  assertBatchParity(
    'pkg entry',
    packageCases.map(pkg => ({ operation: 'pkg.entry', pkg })),
  )
})

const schemaCases = [
  ['plugin', {}],
  ['plugin', { name: 'a' }],
  ['plugin', { name: 'a', version: '1' }],
  ['plugin', { name: 'a', version: '1', initialize: fn }],
  ['plugin', { name: 'a', version: '1', initialize: 'x' }],
  ['plugin', { name: 'a', version: '1', initialize: null }],
  ['plugin', { name: 'a', version: '1', initialize: fn, environments: ['server'] }],
  ['plugin', { name: 'a', version: '1', initialize: fn, environments: ['browser', 'bogus'] }],
  ['plugin', { name: 'a', version: '1', initialize: fn, environments: [1] }],
  ['plugin', { name: 'a', version: '1', initialize: fn, environments: [null] }],
  ['plugin', { name: 'a', version: '1', initialize: fn, environments: [] }],
  ['plugin', { name: 'a', version: '1', initialize: fn, environments: null }],
  ['plugin', { name: 'a', version: '1', initialize: fn, environments: 'server' }],
  ['plugin', { name: 'a', version: '1', initialize: fn, requires: 'b' }],
  ['plugin', { name: 'a', version: '1', initialize: fn, requires: null }],
  ['plugin', { name: 'a', version: '1', initialize: fn, requires: ['b'] }],
  ['plugin', { name: 'a', version: '1', initialize: fn, requires: [1, 'b'] }],
  ['plugin', { name: 1, version: '1', initialize: fn }],
  ['plugin', { name: true, version: '1', initialize: fn }],
  ['plugin', { name: null, version: '1', initialize: fn }],
  ['plugin', { name: '', version: '', initialize: fn }],
  ['plugin', { name: 'a', version: true, initialize: fn }],
  ['plugin', { name: 'a', version: '1.0.0', initialize: fn, extra: 'kept' }],
  ['extractor', {}],
  ['extractor', { name: 'e' }],
  ['extractor', { create: fn }],
  ['extractor', { name: 'e', create: fn }],
  ['extractor', { name: 'e', create: fn, phase: 'meta' }],
  ['extractor', { name: 'e', create: fn, phase: 'raw' }],
  ['extractor', { name: 'e', create: fn, phase: 'file' }],
  ['extractor', { name: 'e', create: fn, phase: 'bogus' }],
  ['extractor', { name: 'e', create: fn, phase: '' }],
  ['extractor', { name: 'e', create: fn, phase: null }],
  ['extractor', { name: 'e', create: fn, phase: 5 }],
  ['extractor', { name: 'e', create: fn, tearDown: fn }],
  ['extractor', { name: 'e', create: fn, tearDown: 'x' }],
  ['extractor', { name: 'e', create: fn, tearDown: null }],
  ['extractor', { name: 'e', create: null }],
  ['extractor', { phase: 'bogus' }],
  ['extractor', { name: 'e', phase: 'bogus', create: 'x', tearDown: 'y' }],
  ['database', {}],
  ['database', { name: 'd' }],
  ['database', { name: 'd', mapEntry: fn }],
  ['database', { name: 'd', mapEntry: fn, order: 5 }],
  ['database', { name: 'd', mapEntry: fn, order: 0 }],
  ['database', { name: 'd', mapEntry: fn, order: -2.5 }],
  ['database', { name: 'd', mapEntry: fn, order: '5' }],
  ['database', { name: 'd', mapEntry: fn, order: '1e3' }],
  ['database', { name: 'd', mapEntry: fn, order: 'x' }],
  ['database', { name: 'd', mapEntry: fn, order: '' }],
  ['database', { name: 'd', mapEntry: fn, order: ' 7 ' }],
  ['database', { name: 'd', mapEntry: fn, order: true }],
  ['database', { name: 'd', mapEntry: fn, order: [] }],
  ['database', { name: 'd', mapEntry: fn, order: null }],
  ['database', { name: 'd', order: 'x', mapEntry: 'y' }],
  ['query', {}],
  ['query', { name: 'q' }],
  ['query', { name: 'q', textFn: fn }],
  ['query', { name: 'q', prepareQuery: fn }],
  ['query', { name: 'q', queryHandler: fn }],
  ['query', { name: 'q', transformRules: [] }],
  ['query', { name: 'q', transformRules: [1] }],
  ['query', { name: 'q', transformRules: 'x' }],
  ['query', { name: 'q', transformRules: null }],
  ['query', { name: 'q', prepareQuery: 'x' }],
  ['query', { name: 'q', textFn: 'x' }],
  ['query', { name: 'q', queryHandler: fn, order: 2 }],
  ['query', { name: 'q', order: null, textFn: fn }],
  ['query', { name: 'q', order: 'x', textFn: 'y' }],
  ['query', { textFn: fn }],
  ['query', { order: 'x' }],
]

test('extension schemas report the same first failure as the oracle', () => {
  const results = assertBatchParity(
    'schema',
    schemaCases.map(([schema, value]) => ({ operation: 'schema.validate', schema, value })),
  )
  assert.ok(results.some(result => result.valid))
  assert.ok(results.some(result => !result.valid))
})

const plugin = { name: 'p', version: '1.0.0' }
const otherPlugin = { name: 'o', version: '2.0.0' }
const allSchemas = ['extractor', 'database', 'query']

const registryCases = [
  {
    label: 'unsupported type',
    schemas: ['extractor'],
    steps: [{ kind: 'register', plugin, type: 'database', extension: { name: 'x', mapEntry: fn } }],
  },
  {
    label: 'missing name',
    schemas: ['extractor'],
    steps: [{ kind: 'register', plugin, type: 'extractor', extension: { create: fn } }],
  },
  {
    label: 'empty name',
    schemas: ['extractor'],
    steps: [{ kind: 'register', plugin, type: 'extractor', extension: { name: '', create: fn } }],
  },
  {
    label: 'invalid extension',
    schemas: ['extractor'],
    steps: [{ kind: 'register', plugin, type: 'extractor', extension: { name: 'e' } }],
  },
  {
    label: 'disabled extension is skipped',
    schemas: ['extractor'],
    disabled: ['p.e'],
    steps: [{ kind: 'register', plugin, type: 'extractor', extension: { name: 'e', create: fn } }],
  },
  {
    label: 'disabled name is scoped to its plugin',
    schemas: ['extractor'],
    disabled: ['p.e'],
    steps: [{ kind: 'register', plugin: otherPlugin, type: 'extractor', extension: { name: 'e', create: fn } }],
  },
  {
    label: 'disabled check runs before the schema',
    schemas: ['extractor'],
    disabled: ['p.e'],
    steps: [{ kind: 'register', plugin, type: 'extractor', extension: { name: 'e' } }],
  },
  {
    label: 'disabled check runs before the type lookup',
    schemas: ['extractor'],
    disabled: ['p.e'],
    steps: [{ kind: 'register', plugin, type: 'unknown', extension: { name: 'e', create: fn } }],
  },
  {
    label: 'schema defaults are not stored',
    schemas: allSchemas,
    steps: [
      { kind: 'register', plugin, type: 'extractor', extension: { name: 'e', create: fn } },
      { kind: 'register', plugin, type: 'database', extension: { name: 'd', mapEntry: fn } },
      { kind: 'register', plugin, type: 'query', extension: { name: 'q', textFn: fn } },
    ],
  },
  {
    label: 'registration order is preserved across plugins',
    schemas: allSchemas,
    steps: [
      { kind: 'register', plugin: otherPlugin, type: 'query', extension: { name: 'q1', textFn: fn } },
      { kind: 'register', plugin, type: 'extractor', extension: { name: 'e1', create: fn } },
      { kind: 'register', plugin: otherPlugin, type: 'database', extension: { name: 'd1', mapEntry: fn } },
      { kind: 'register', plugin, type: 'extractor', extension: { name: 'e2', create: fn, phase: 'meta' } },
    ],
  },
  {
    label: 'a failed registration does not add an entry',
    schemas: allSchemas,
    steps: [
      { kind: 'register', plugin, type: 'extractor', extension: { name: 'e1', create: fn } },
      { kind: 'register', plugin, type: 'extractor', extension: { name: 'e2', create: 'x' } },
      { kind: 'register', plugin, type: 'extractor', extension: { name: 'e3', create: fn } },
    ],
  },
  {
    label: 'legacy factory registers extractors, mappers, then queries',
    schemas: allSchemas,
    steps: [
      {
        kind: 'legacy',
        plugin,
        factory: {
          queryPlugins: [{ name: 'q1', textFn: fn }],
          extractors: [{ name: 'e1', create: fn }, { name: 'e2', create: fn }],
          databaseMappers: [{ name: 'd1', mapEntry: fn }],
        },
      },
    ],
  },
  {
    label: 'legacy factory without methods registers nothing',
    schemas: allSchemas,
    steps: [{ kind: 'legacy', plugin, factory: {} }],
  },
  {
    label: 'legacy factory stops at the first invalid extension',
    schemas: allSchemas,
    steps: [
      {
        kind: 'legacy',
        plugin,
        factory: {
          extractors: [{ name: 'e1', create: fn }, { name: 'bad' }, { name: 'e3', create: fn }],
          databaseMappers: [{ name: 'd1', mapEntry: fn }],
        },
      },
    ],
  },
  {
    label: 'legacy factory honours disabled extensions',
    schemas: allSchemas,
    disabled: ['p.e1'],
    steps: [
      {
        kind: 'legacy',
        plugin,
        factory: { extractors: [{ name: 'e1', create: fn }, { name: 'e2', create: fn }] },
      },
    ],
  },
  {
    label: 'query extensions still need one capability',
    schemas: allSchemas,
    steps: [{ kind: 'register', plugin, type: 'query', extension: { name: 'q', order: 3 } }],
  },
  {
    label: 'supported types keep their binding order',
    schemas: ['query', 'extractor', 'database'],
    steps: [],
  },
]

test('extension registry matches the oracle', () => {
  for (const testCase of registryCases) {
    const request = {
      operation: 'registry',
      schemas: testCase.schemas,
      disabled: testCase.disabled ?? [],
      steps: testCase.steps,
    }
    assertParity(`registry ${testCase.label}`, runGo(request), runOracle(request))
  }
})

test('duplicate extension names retain the accepted Go rejection', () => {
  const request = {
    operation: 'registry',
    schemas: allSchemas,
    steps: [
      { kind: 'register', plugin, type: 'extractor', extension: { name: 'same', create: fn } },
      { kind: 'register', plugin, type: 'extractor', extension: { name: 'same', create: fn } },
    ],
  }
  const oracle = runOracle(request)
  assert.deepEqual(oracle.errors, [null, null])
  assert.equal(oracle.entries.length, 2)

  const go = runGo(request)
  assert.deepEqual(go.errors, [
    null,
    'Registration error for plugin p: duplicate extractor extension same',
  ])
  assert.deepEqual(go.entries, [oracle.entries[0]])
  assert.deepEqual(go.types, oracle.types)
  assert.deepEqual(go.logs, oracle.logs)
})

test('extension registry keeps a disabled extension out of the entries', () => {
  const request = {
    operation: 'registry',
    schemas: ['extractor'],
    disabled: ['p.e'],
    steps: [{ kind: 'register', plugin, type: 'extractor', extension: { name: 'e', create: fn } }],
  }
  const oracle = runOracle(request)
  assert.deepEqual(oracle.entries, [])
  assert.equal(oracle.errors[0], null)
  assert.equal(oracle.logs.length, 1)
  assertParity('registry disabled skip', runGo(request), oracle)
})

test('plugin parity comparator has teeth', () => {
  const request = { operation: 'resolve', plugins: [context('a', '1.0.0', ['b']), context('b', '1.0.0')] }
  const expected = runOracle(request)
  assert.deepEqual(expected.names, ['b', 'a'])

  const perturbed = structuredClone(expected)
  perturbed.names.reverse()
  assert.throws(
    () => assertParity('perturbed resolve', perturbed, expected),
    /perturbed resolve parity mismatch/,
  )
})
