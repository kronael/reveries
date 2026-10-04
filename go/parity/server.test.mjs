import assert from 'node:assert/strict'
import { spawnSync } from 'node:child_process'
import test from 'node:test'

import { assertParity } from './compare.mjs'

const parityBinary = process.env.PARITY_BIN

const oracleScript = new URL('./server_oracle.mjs', import.meta.url).pathname

function runOracle(request) {
  const result = spawnSync(process.execPath, [oracleScript], {
    input: JSON.stringify(request),
    stdio: ['pipe', 'pipe', 'pipe', 'pipe'],
    maxBuffer: 64 * 1024 * 1024,
  })
  if (result.status !== 0) {
    throw new Error(`server oracle failed: ${result.stderr?.toString()}`)
  }
  return JSON.parse(result.output[3].toString())
}

function runGo(request) {
  const result = spawnSync(parityBinary, ['server'], {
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
  for (const [index, request] of requests.entries()) {
    assertParity(
      `${label} ${JSON.stringify(request).slice(0, 160)}`,
      go.results[index],
      oracle.results[index],
    )
  }
  return oracle.results
}

test('the default whitelist rules match the oracle', () => {
  const request = { operation: 'defaultRules' }
  const oracle = runOracle(request)
  assert.deepEqual(oracle.rules, ['allow:127/8', 'deny:all'])
  assertParity('default rules', runGo(request), oracle)
})

const ruleValues = [
  '127/8',
  '127.0.0.1',
  '127.0.0.1/32',
  '10/8',
  '10.0/16',
  '10.0.0/24',
  '192.168.1.0/24',
  '0/0',
  '0.0.0.0/0',
  '255.255.255.255',
  '255.255.255.255/32',
  '1/1',
  '1/31',
  '1/32',
  // A zero mask shifts by 32, which the shift count mask turns into no shift.
  '1/0',
  '1/33',
  '1/99',
  'localhost',
  'all',
  'unknown',
  '',
  '999.999.999.999',
  '1.2.3.4.5',
  'example.com',
  '10.',
  '/8',
]

test('whitelist rule compilation matches the oracle', () => {
  const results = assertBatchParity(
    'compile rules',
    ruleValues.map(value => ({
      operation: 'compileRules',
      rules: [{ type: 'allow', value }],
    })),
  )
  assert.equal(results.length, ruleValues.length)
})

const addresses = [
  '127.0.0.1',
  '127.1.2.3',
  '::ffff:127.0.0.1',
  '::ffff:10.0.0.1',
  '10.0.0.1',
  '10.255.255.255',
  '192.168.1.5',
  '192.168.2.5',
  '0.0.0.0',
  '255.255.255.255',
  '8.8.8.8',
  '::1',
  'not-an-ip',
  '',
  '1.2.3',
  '1.2.3.4.5',
]

const ruleSets = [
  [{ type: 'allow', value: '127/8' }, { type: 'deny', value: 'all' }],
  [{ type: 'allow', value: 'localhost' }, { type: 'deny', value: 'all' }],
  [{ type: 'deny', value: 'all' }],
  [{ type: 'allow', value: 'all' }],
  [],
  [{ type: 'deny', value: '10/8' }, { type: 'allow', value: 'all' }],
  [{ type: 'allow', value: '192.168.1.0/24' }, { type: 'deny', value: 'all' }],
  [{ type: 'allow', value: '0/0' }],
  [{ type: 'deny', value: 'unknown' }, { type: 'allow', value: 'all' }],
  [{ type: 'allow', value: '255.255.255.255/32' }, { type: 'deny', value: 'all' }],
  [{ type: 'allow', value: '1/0' }, { type: 'deny', value: 'all' }],
]

test('address whitelisting matches the oracle for every rule set', () => {
  const requests = []
  for (const rules of ruleSets) {
    for (const ip of addresses) {
      requests.push({ operation: 'isWhitelistIp', rules, ip })
    }
  }
  const results = assertBatchParity('whitelist', requests)
  assert.equal(results.length, ruleSets.length * addresses.length)
  assert.ok(results.some(result => result.allowed))
  assert.ok(results.some(result => !result.allowed))
})

test('loopback is allowed and the public internet denied by default', () => {
  const rules = [{ type: 'allow', value: '127/8' }, { type: 'deny', value: 'all' }]
  const allowed = runOracle({ operation: 'isWhitelistIp', rules, ip: '127.0.0.1' })
  const denied = runOracle({ operation: 'isWhitelistIp', rules, ip: '8.8.8.8' })
  assert.equal(allowed.allowed, true)
  assert.equal(denied.allowed, false)
  assertParity(
    'loopback allowed',
    runGo({ operation: 'isWhitelistIp', rules, ip: '127.0.0.1' }),
    allowed,
  )
  assertParity(
    'public denied',
    runGo({ operation: 'isWhitelistIp', rules, ip: '8.8.8.8' }),
    denied,
  )
})

/** Verifies a one-field perturbation is rejected by the shared comparator. */
test('server parity comparator has teeth', () => {
  const request = {
    operation: 'compileRules',
    rules: [{ type: 'allow', value: '10/8' }],
  }
  const expected = runOracle(request)
  const perturbed = structuredClone(expected)
  perturbed.rules[0].networkMask = 0
  assert.throws(
    () => assertParity('perturbed rules', perturbed, expected),
    /perturbed rules parity mismatch/,
  )
})

const users = [
  { username: 'alice', password: '{SHA256-salted}hr8bVIove6w/esTk.wMXPDSIkhCzGTLUzayoaq9hSXMbKFSh4lTxf2eInS8Q=' },
  { username: 'bob', password: '{SHA}GpHWL3ymc5liWkNopqtdSjuqYHM=' },
  { username: 'carol', password: '{PLAIN}plain' },
  { username: 'dave', password: 'bare' },
  { username: 'erin', password: '{SHA256-salted}nodot' },
]

test('user passwords match as the oracle matches them', () => {
  const cases = [
    ['alice', 'secret'],
    ['alice', 'Secret'],
    ['alice', 'secret '],
    ['bob', 'pw'],
    ['bob', 'PW'],
    ['carol', 'plain'],
    ['carol', '{PLAIN}plain'],
    ['carol', 'other'],
    ['dave', 'bare'],
    ['dave', 'other'],
    ['erin', '{SHA256-salted}nodot'],
    ['erin', 'nodot'],
    ['alice', ''],
    ['', 'secret'],
    ['', ''],
    ['nobody', 'secret'],
    ['Alice', 'secret'],
  ]
  const results = assertBatchParity(
    'matches user',
    cases.map(([username, password]) => ({ operation: 'matchesUser', users, username, password })),
  )
  assert.deepEqual(
    results.map(result => result.matches),
    [true, false, false, true, false, true, false, false, true, false, false, false, false, false, false, false, false],
  )
})

// Divergence RV71: the oracle crashes on a user name that is a member of
// Object.prototype, the Go server does not know it as a user.
test('a user named after an Object.prototype member is unknown to the Go server', () => {
  for (const username of ['constructor', 'toString', '__proto__']) {
    const request = { operation: 'matchesUser', users, username, password: 'x' }
    assert.deepEqual(runOracle(request), { throws: true }, `oracle ${username}`)
    assert.deepEqual(runGo(request), { matches: false }, `go ${username}`)
  }
})

const basic = userinfo => `Basic ${Buffer.from(userinfo).toString('base64')}`
const remote = { 'x-forwarded-for': '10.0.0.1' }
const withBasic = (userinfo, headers = remote) => ({ ...headers, authorization: basic(userinfo) })

const authCases = [
  { label: 'loopback without credentials', users, headers: {} },
  { label: 'remote without credentials', users, headers: remote },
  ...[
    ['alice', 'secret'],
    ['bob', 'pw'],
    ['carol', 'plain'],
    ['dave', 'bare'],
  ].map(([user, pw]) => ({ label: `remote ${user} right`, users, headers: withBasic(`${user}:${pw}`) })),
  { label: 'wrong password', users, headers: withBasic('alice:wrong') },
  { label: 'no colon', users, headers: withBasic('alice') },
  { label: 'extra colon', users, headers: withBasic('alice:secret:extra') },
  { label: 'empty password', users, headers: withBasic('alice:') },
  { label: 'empty user', users, headers: withBasic(':secret') },
  { label: 'colon only', users, headers: { ...remote, authorization: 'Basic Og==' } },
  { label: 'url-safe alphabet', users, headers: { ...remote, authorization: `Basic ${Buffer.from('alice:s~~ret').toString('base64url')}` } },
  { label: 'missing padding', users, headers: { ...remote, authorization: `Basic ${Buffer.from('bob:pw').toString('base64').replace(/=+$/, '')}` } },
  { label: 'url-safe user with high bytes', users, headers: { ...remote, authorization: `Basic ${Buffer.from([0x61, 0xfb, 0xff, 0x3a, 0x70]).toString('base64url')}` } },
  { label: 'embedded space in the payload', users, headers: { ...remote, authorization: `Basic ${basic('alice:secret').slice(6, 12)} ${basic('alice:secret').slice(12)}` } },
  { label: 'stray star in the payload', users, headers: { ...remote, authorization: `Basic ${basic('alice:secret').slice(6, 12)}*${basic('alice:secret').slice(12)}` } },
  { label: 'lower case scheme', users, headers: { ...remote, authorization: basic('alice:secret').replace('Basic', 'basic') } },
  { label: 'bearer', users, headers: { ...remote, authorization: 'Bearer x' } },
  { label: 'only the first part is read', users, headers: { ...remote, authorization: `${basic('alice:secret')} ignored` } },
  { label: 'user from loopback is named, not checked', users, headers: { authorization: basic('mallory:x') } },
  { label: 'deny all refuses loopback', users, rules: [{ type: 'deny', value: 'all' }], headers: { 'x-forwarded-for': '127.0.0.1' } },
  { label: 'deny all with credentials', users, rules: [{ type: 'deny', value: 'all' }], headers: withBasic('alice:secret', {}) },
  { label: 'empty rules allow everyone', users, rules: [], headers: remote },
  { label: 'allow a network', users, rules: [{ type: 'allow', value: '10/8' }, { type: 'deny', value: 'all' }], headers: remote },
  { label: 'forwarded list uses the leftmost address', users, headers: { 'x-forwarded-for': ['127.0.0.1', '10.0.0.1'] } },
  { label: 'no users, remote', users: [], headers: remote },
  { label: 'no users, credentials are only named', users: [], headers: withBasic('alice:wrong') },
  { label: 'no users, deny all is not applied', users: [], rules: [{ type: 'deny', value: 'all' }], headers: remote },
]

// Statuses only: the oracle answers its error page, the Go server a plain
// 500 with the same status.
const statusOnlyCases = [
  { label: 'a Basic header without a payload', users, headers: { ...remote, authorization: 'Basic' } },
  // Header values lose their trailing blanks on the wire, so this is "Basic".
  { label: 'two spaces after the scheme', users, headers: { ...remote, authorization: 'Basic  ' } },
]

test('requests through the auth middleware are answered as the oracle answers', () => {
  const requests = authCases.map(({ users: caseUsers, rules, headers }) => ({
    operation: 'authRequest',
    users: caseUsers,
    rules,
    headers,
  }))
  const results = assertBatchParity('auth request', requests)
  const statuses = new Set(results.map(result => result.status))
  assert.deepEqual([...statuses].sort(), [200, 401])
  assert.ok(results.some(result => result.wwwAuthenticate === 'Basic realm="HomeGallery"'))
})

test('a Basic header without a payload is a server error in both', () => {
  for (const { users: caseUsers, headers } of statusOnlyCases) {
    const request = { operation: 'authRequest', users: caseUsers, headers }
    assert.equal(runOracle(request).status, 500)
    assert.equal(runGo(request).status, 500)
  }
})

// Divergence RV71: the oracle crashes with a 500 on a user name that is a
// member of Object.prototype, the Go server answers 401.
test('a user named constructor is refused by the Go server', () => {
  const request = { operation: 'authRequest', users, headers: withBasic('constructor:x') }
  assert.equal(runOracle(request).status, 500)
  const go = runGo(request)
  assert.equal(go.status, 401)
  assert.equal(go.wwwAuthenticate, 'Basic realm="HomeGallery"')
})

test('the client address is the one the oracle reports', () => {
  const values = [
    undefined,
    [''],
    ['1.2.3.4'],
    ['1.2.3.4, 5.6.7.8'],
    ['  1.2.3.4  ,  5.6.7.8 '],
    [',,'],
    ['a b, c'],
    ['1.1.1.1', '2.2.2.2'],
    ['unknown'],
    ['::1'],
    ['127.0.0.1'],
  ]
  const results = assertBatchParity(
    'client ip',
    values.map(forwardedFor => ({ operation: 'clientIp', forwardedFor })),
  )
  assert.equal(results[0].ip, '127.0.0.1')
  assert.equal(results[3].ip, '1.2.3.4')
})

test('the auth parity comparator has teeth', () => {
  const request = { operation: 'authRequest', users, headers: remote }
  const expected = runOracle(request)
  assert.equal(expected.status, 401)
  const perturbed = structuredClone(expected)
  perturbed.status = 200
  assert.throws(
    () => assertParity('perturbed auth', perturbed, expected),
    /perturbed auth parity mismatch/,
  )
})
