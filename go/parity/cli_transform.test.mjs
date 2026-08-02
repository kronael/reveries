import { spawnSync } from 'node:child_process'
import test from 'node:test'

import { assertParity } from './compare.mjs'

const parityBinary = process.env.PARITY_BIN
const oracleScript = new URL('./cli_transform_oracle.mjs', import.meta.url).pathname

function runOracle(request) {
  const result = spawnSync(process.execPath, [oracleScript], {
    input: JSON.stringify(request),
    stdio: ['pipe', 'pipe', 'pipe', 'pipe'],
    maxBuffer: 16 * 1024 * 1024,
  })
  if (result.status !== 0) {
    throw new Error(`cli transform oracle failed: ${result.stderr?.toString()}`)
  }
  return JSON.parse(result.output[3].toString())
}

function runGo(request) {
  const result = spawnSync(parityBinary, ['cli.transform'], {
    input: JSON.stringify(request),
    maxBuffer: 16 * 1024 * 1024,
  })
  if (result.status !== 0) {
    throw new Error(`parity binary failed: ${result.stderr.toString()}`)
  }
  return JSON.parse(result.stdout.toString())
}

const cases = [
  // The users option expands "name:password" pairs and appends them.
  { command: 'server', args: { user: ['alice:secret', 'bob:pass'] } },
  { command: 'server', args: { user: ['alice:with:colons'] } },
  // An entry without a separator is dropped.
  { command: 'server', args: { user: ['nocolon', 'bob:pass'] } },
  { command: 'server', args: { user: ['nocolon'] } },
  { command: 'server', args: { user: [] } },
  // An empty username and an empty password are both kept.
  { command: 'server', args: { user: [':secret', 'alice:'] } },
  // The users option appends to what the configuration already carries.
  {
    command: 'server',
    args: { user: ['bob:pass'] },
    config: { server: { auth: { users: [{ username: 'alice', password: 'a' }] } } },
  },
  // The whitelist rules expand the same way but replace instead of append.
  { command: 'server', args: { ipWhitelistRule: ['allow:10.0.0.0/8', 'deny:0.0.0.0/0'] } },
  {
    command: 'server',
    args: { ipWhitelistRule: ['allow:10.0.0.0/8'] },
    config: { server: { auth: { rules: [{ type: 'deny', value: 'x' }] } } },
  },
  { command: 'server', args: { ipWhitelistRule: ['norule'] } },
  // The plain mappings of the same table still write through.
  { command: 'server', args: { host: '0.0.0.0', port: 3000, storage: '/store' } },
  { command: 'server', args: { openBrowser: false, importSources: true } },
  // The export table negates the edit flag.
  { command: 'export', args: { edit: true } },
  { command: 'export', args: { edit: false } },
  // A negation reads truthiness, not just a boolean.
  { command: 'export', args: { edit: '' } },
  { command: 'export', args: { edit: 'yes' } },
  { command: 'export', args: { edit: 0 } },
  { command: 'export', args: { edit: null } },
  { command: 'export', args: { database: '/db', keep: true, query: 'tag:x' } },
  // The extractor clamps its api server numbers into the allowed range.
  { command: 'extractor', args: { apiServerTimeout: 30 } },
  { command: 'extractor', args: { apiServerTimeout: 0 } },
  { command: 'extractor', args: { apiServerTimeout: 1000 } },
  { command: 'extractor', args: { apiServerTimeout: 1 } },
  { command: 'extractor', args: { apiServerTimeout: 300 } },
  { command: 'extractor', args: { apiServerTimeout: 2.5 } },
  { command: 'extractor', args: { apiServerTimeout: -5 } },
  { command: 'extractor', args: { apiServerConcurrent: 50 } },
  { command: 'extractor', args: { apiServerConcurrent: 0 } },
  { command: 'extractor', args: { apiServerConcurrent: 7 } },
  // A list option splits on commas and flattens the result.
  { command: 'extractor', args: { useNative: ['vipsthumbnail'] } },
  { command: 'extractor', args: { useNative: ['vipsthumbnail,ffprobe'] } },
  { command: 'extractor', args: { useNative: ['a,b', 'c'] } },
  { command: 'extractor', args: { geoAddressLanguage: ['en,de', 'fr'] } },
  // An empty list leaves the configuration alone.
  {
    command: 'extractor',
    args: { useNative: [] },
    config: { extractor: { useNative: ['configured'] } },
  },
  // A single empty string still splits to one empty entry.
  { command: 'extractor', args: { useNative: [''] } },
  { command: 'extractor', args: { useNative: ['a,,b'] } },
  // The plain extractor mappings write through unchanged.
  { command: 'extractor', args: { concurrent: 4, skip: 0, printEntry: true } },
  // The tables without transformations still map.
  { command: 'database', args: { index: ['a.idx'], storage: '/store' } },
  { command: 'storage', args: { storage: '/store', dryRun: true } },
]

test('the command argument tables match the oracle', () => {
  const request = { cases }
  assertParity('cli transform', runGo(request), runOracle(request))
})

test('cli transform parity comparator has teeth', () => {
  const request = { cases: [{ command: 'server', args: { user: ['alice:secret'] } }] }
  const oracle = runOracle(request)
  const perturbed = JSON.parse(JSON.stringify(oracle))
  perturbed.results[0].config.server.auth.users[0].password = 'wrong'
  let failed = false
  try {
    assertParity('cli transform', perturbed, oracle)
  } catch {
    failed = true
  }
  if (!failed) {
    throw new Error('the comparator accepted a perturbed result')
  }
})
