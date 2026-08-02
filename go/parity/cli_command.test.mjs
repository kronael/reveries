import assert from 'node:assert/strict'
import { spawnSync } from 'node:child_process'
import test from 'node:test'

import { assertParity } from './compare.mjs'

const parityBinary = process.env.PARITY_BIN
const oracleScript = new URL('./cli_command_oracle.mjs', import.meta.url).pathname

function runOracle() {
  const result = spawnSync(process.execPath, [oracleScript], {
    input: '{}',
    stdio: ['pipe', 'pipe', 'pipe', 'pipe'],
    maxBuffer: 16 * 1024 * 1024,
  })
  if (result.status !== 0) {
    throw new Error(`cli command oracle failed: ${result.stderr?.toString()}`)
  }
  return JSON.parse(result.output[3].toString())
}

function runGo() {
  const result = spawnSync(parityBinary, ['cli.command'], {
    input: '{}',
    maxBuffer: 16 * 1024 * 1024,
  })
  if (result.status !== 0) {
    throw new Error(`parity binary failed: ${result.stderr.toString()}`)
  }
  return JSON.parse(result.stdout.toString())
}

test('every command contract matches the oracle', () => {
  const oracle = runOracle()
  const go = runGo()
  assert.equal(oracle.commands.length, 11)
  for (const [index, command] of oracle.commands.entries()) {
    assertParity(`command ${command.names.join('|')}`, go.commands[index], command)
  }
})

test('the database command contract matches the oracle', () => {
  const oracle = runOracle()
  assertParity('database command', runGo().command, oracle.command)
  assert.deepEqual(oracle.command.names, ['database'])
  assert.equal(oracle.command.describe, 'Database commands')
})

test('the create subcommand is also the default', () => {
  const oracle = runOracle()
  assert.equal(oracle.command.subcommands.length, 2)
  assert.deepEqual(oracle.command.subcommands[0].names, ['create', '$0'])
  assertParity('create subcommand', runGo().command.subcommands, oracle.command.subcommands)
})

test('the create options declare their aliases and kinds', () => {
  const oracle = runOracle()
  const options = oracle.command.subcommands[0].options
  const byName = Object.fromEntries(options.map(option => [option.name, option]))

  assert.equal(byName.index.alias, 'i')
  assert.equal(byName.index.array, true)
  assert.equal(byName.journal.string, true)
  assert.equal(byName['exclude-from-file'].alias, 'E')
  assertParity('create options', runGo().command.subcommands[0].options, options)
})

test('the auto config option defaults to searching', () => {
  const oracle = runOracle()
  const autoConfig = oracle.command.options.find(option => option.name == 'auto-config')
  assert.equal(autoConfig.default, true)
  assert.equal(autoConfig.boolean, true)
  assertParity('top level options', runGo().command.options, oracle.command.options)
})

test('the remove subcommand declares a multi alias flag', () => {
  const oracle = runOracle()
  const remove = oracle.command.subcommands[1]
  assert.deepEqual(remove.names, ['remove'])
  const keep = remove.options.find(option => option.name == 'keep')
  // A flag may declare several aliases at once.
  assert.deepEqual(keep.alias, ['k', 'inverse'])
  assertParity('remove subcommand', runGo().command.subcommands[1], remove)
})

test('the argument mapping and required paths match the oracle', () => {
  const oracle = runOracle()
  const go = runGo()
  assertParity('arg mappings', go.argMappings, oracle.argMappings)
  assertParity('required paths', go.requiredPaths, oracle.requiredPaths)
  assertParity('supported types', go.supportedTypes, oracle.supportedTypes)
})

/** Verifies a one-field perturbation is rejected by the shared comparator. */
test('cli command parity comparator has teeth', () => {
  const expected = runOracle().command
  const perturbed = structuredClone(expected)
  perturbed.options[0].alias = 'x'
  assert.throws(
    () => assertParity('perturbed command', perturbed, expected),
    /perturbed command parity mismatch/,
  )
})
