import assert from 'node:assert/strict'
import { spawnSync } from 'node:child_process'
import test from 'node:test'

import { assertParity } from './compare.mjs'

const parityBinary = process.env.PARITY_BIN
const oracleScript = new URL('./cli_options_oracle.mjs', import.meta.url).pathname

function runOracle() {
  const result = spawnSync(process.execPath, [oracleScript], {
    input: '{}',
    stdio: ['pipe', 'pipe', 'pipe', 'pipe'],
    maxBuffer: 16 * 1024 * 1024,
  })
  if (result.status !== 0) {
    throw new Error(`cli options oracle failed: ${result.stderr?.toString()}`)
  }
  return JSON.parse(result.output[3].toString())
}

function runGo() {
  const result = spawnSync(parityBinary, ['cli.options'], {
    input: '{}',
    maxBuffer: 16 * 1024 * 1024,
  })
  if (result.status !== 0) {
    throw new Error(`parity binary failed: ${result.stderr.toString()}`)
  }
  return JSON.parse(result.stdout.toString())
}

test('the global option table matches the oracle', () => {
  const oracle = runOracle()
  assertParity('global options', runGo().options, oracle.options)
  assert.ok(oracle.options.some(option => option.name == 'log-level'))
  assert.ok(oracle.options.some(option => option.name == 'full-version'))
})

test('the registered commands match the oracle', () => {
  const oracle = runOracle()
  assertParity('commands', runGo().commands, oracle.commands)
  // The interactive command is also the default command.
  assert.deepEqual(oracle.commands.at(-3), ['interactive', '$0'])
  assert.equal(oracle.commands.length, 11)
})

test('the usage and epilog match the oracle', () => {
  const oracle = runOracle()
  const go = runGo()
  assert.equal(go.usage, oracle.usage)
  assert.equal(go.epilog, oracle.epilog)
  assert.equal(go.env, oracle.env)
})

test('the log levels are declared in order', () => {
  const oracle = runOracle()
  const level = oracle.options.find(option => option.name == 'log-level')
  assert.deepEqual(level.choices, ['trace', 'debug', 'info', 'warn', 'error', 'silent'])
  const fileLevel = oracle.options.find(option => option.name == 'log-file-level')
  // A log file has no silent level.
  assert.deepEqual(fileLevel.choices, ['trace', 'debug', 'info', 'warn', 'error'])
  assert.equal(fileLevel.default, 'debug')
  assertParity('log levels', runGo().options, oracle.options)
})

/** Verifies a one-field perturbation is rejected by the shared comparator. */
test('cli options parity comparator has teeth', () => {
  const expected = runOracle().options
  const perturbed = structuredClone(expected)
  perturbed[0].describe = 'changed'
  assert.throws(
    () => assertParity('perturbed options', perturbed, expected),
    /perturbed options parity mismatch/,
  )
})
