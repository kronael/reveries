import assert from 'node:assert/strict'
import { spawnSync } from 'node:child_process'
import test from 'node:test'

import { formatDate } from '../../packages/common/dist/format/format-date.js'

import { assertParity } from './compare.mjs'

const parityBinary = process.env.PARITY_BIN
const string = value => ({ kind: 'string', value })
const number = value => ({ kind: 'number', value })

function runGo(request) {
  const result = spawnSync(parityBinary, ['common.format'], {
    encoding: 'utf8',
    input: JSON.stringify(request),
  })
  assert.equal(result.status, 0, result.stderr)
  return JSON.parse(result.stdout)
}

test('date formatting preserves JavaScript local-time semantics', () => {
  assert.equal(process.env.TZ, 'America/New_York')
  const cases = [
    [string('2024-01-01'), '2023-12-31 19:00:00'],
    [string('2024-02-30'), '2024-02-29 19:00:00'],
    [string('2024-02-29T23:04:05.678Z'), '2024-02-29 18:04:05'],
    [number(1), '1969-12-31 19:00:00'],
  ]
  for (const [value, expected] of cases) {
    const request = {
      operation: 'date',
      format: '%Y-%m-%d %H:%M:%S',
      value,
    }
    const decoded = value.kind === 'number' ? value.value : value.value
    const oracle = { formatted: formatDate(request.format, decoded) }
    assertParity(`timezone golden ${JSON.stringify(value)}`, oracle, {
      formatted: expected,
    })
    assertParity(`timezone Go ${JSON.stringify(value)}`, runGo(request), oracle)
  }
})
