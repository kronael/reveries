import assert from 'node:assert/strict'
import { spawnSync } from 'node:child_process'
import test from 'node:test'

import { assertParity } from './compare.mjs'

const parityBinary = process.env.PARITY_BIN
const oracleScript = new URL('./cli_arg_mappings_oracle.mjs', import.meta.url).pathname

function runOracle(command) {
  const result = spawnSync(process.execPath, [oracleScript], {
    input: JSON.stringify({ command }),
    stdio: ['pipe', 'pipe', 'pipe', 'pipe'],
    maxBuffer: 16 * 1024 * 1024,
  })
  if (result.status !== 0) {
    throw new Error(`cli arg mapping oracle failed: ${result.stderr?.toString()}`)
  }
  return JSON.parse(result.output[3].toString())
}

function runGo(command) {
  const result = spawnSync(parityBinary, ['cli.arg-mappings'], {
    input: JSON.stringify({ command }),
    maxBuffer: 16 * 1024 * 1024,
  })
  if (result.status !== 0) {
    throw new Error(`parity binary failed: ${result.stderr.toString()}`)
  }
  return JSON.parse(result.stdout.toString())
}

const commands = ['database', 'export', 'fetch', 'plugin', 'storage', 'server']

test('every argument table matches the oracle', () => {
  for (const command of commands) {
    assertParity(`arg mappings ${command}`, runGo(command), runOracle(command))
  }
})

test('the server table declares its shorthand transforms', () => {
  const oracle = runOracle('server')
  const byArg = Object.fromEntries(oracle.mappings.map(entry => [entry.arg, entry]))

  assert.equal(byArg.user.type, 'add')
  assert.equal(byArg.user.transform, 'users')
  assert.equal(byArg.ipWhitelistRule.transform, 'rules')
  // The configuration key is misspelled while the argument is not.
  assert.equal(byArg.remoteConsoleToken.path, 'server.removeConsoleToken')
  assertParity('server table', runGo('server'), oracle)
})

test('the export table negates its edit flag', () => {
  const oracle = runOracle('export')
  const edit = oracle.mappings.find(entry => entry.arg == 'edit')
  assert.equal(edit.path, 'export.disableEdit')
  assert.equal(edit.transform, 'negate')
  assertParity('export table', runGo('export'), oracle)
})

test('an unknown command has no table on either side', () => {
  assert.equal(runOracle('missing').mappings, null)
  assert.equal(runGo('missing').mappings, null)
})

/** Verifies a one-field perturbation is rejected by the shared comparator. */
test('cli arg mapping parity comparator has teeth', () => {
  const expected = runOracle('storage')
  const perturbed = structuredClone(expected)
  perturbed.mappings[0].path = 'other.path'
  assert.throws(
    () => assertParity('perturbed mappings', perturbed, expected),
    /perturbed mappings parity mismatch/,
  )
})
