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
