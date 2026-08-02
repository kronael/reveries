import assert from 'node:assert/strict'
import { spawnSync } from 'node:child_process'
import test from 'node:test'

import { assertParity } from './compare.mjs'

const parityBinary = process.env.PARITY_BIN
const oracleScript = new URL('./api_error_oracle.mjs', import.meta.url).pathname

function runOracle(request) {
  const result = spawnSync(process.execPath, [oracleScript], {
    input: JSON.stringify(request),
    stdio: ['pipe', 'pipe', 'pipe', 'pipe'],
    maxBuffer: 64 * 1024 * 1024,
  })
  if (result.status !== 0) {
    throw new Error(`api error oracle failed: ${result.stderr?.toString()}`)
  }
  return JSON.parse(result.output[3].toString())
}

function runGo(request) {
  const result = spawnSync(parityBinary, ['server.error'], {
    input: JSON.stringify(request),
    maxBuffer: 64 * 1024 * 1024,
  })
  if (result.status !== 0) {
    throw new Error(`parity binary failed: ${result.stderr.toString()}`)
  }
  return JSON.parse(result.stdout.toString())
}

const cases = [
  { code: 404, message: 'File not found' },
  { code: 405, message: 'Method is not allowed' },
  { code: 400, message: 'Bad request' },
  { code: 500, message: 'Internal error' },
  { code: 404, message: '' },
  { code: 404, message: 'Quotes " and \\ backslash' },
  { code: 404, message: 'Unicode Grüße 😀' },
  { code: 404, message: 'Angle < brackets > and & ampersand' },
  { code: 404, message: 'Line\nbreak\ttab' },
]

test('api error bodies match the oracle', () => {
  const requests = cases.map(testCase => ({
    operation: 'sendError',
    code: testCase.code,
    message: testCase.message,
  }))
  const oracle = runOracle({ operation: 'batch', requests })
  const go = runGo({ operation: 'batch', requests })
  for (const [index, testCase] of cases.entries()) {
    assertParity(
      `api error ${testCase.code} ${JSON.stringify(testCase.message)}`,
      go.results[index],
      oracle.results[index],
    )
  }
})

test('the error body keeps its field order', () => {
  const request = { operation: 'sendError', code: 404, message: 'File not found' }
  const oracle = runOracle(request)
  assert.equal(oracle.status, 404)
  assert.equal(oracle.body, '{"error":{"code":404,"message":"File not found"}}')
  assertParity('field order', runGo(request), oracle)
})

/** Verifies a one-field perturbation is rejected by the shared comparator. */
test('api error parity comparator has teeth', () => {
  const request = { operation: 'sendError', code: 404, message: 'File not found' }
  const expected = runOracle(request)
  const perturbed = { ...expected, body: expected.body.replace('404', '400') }
  assert.throws(
    () => assertParity('perturbed body', perturbed, expected),
    /perturbed body parity mismatch/,
  )
})
