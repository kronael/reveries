import assert from 'node:assert/strict'
import { spawnSync } from 'node:child_process'
import test from 'node:test'

import {
  canonicalJSON,
  float64Hex,
  installParityRuntime,
  parity,
  traceSchema,
  TraceBuffer,
} from '../../packages/common/dist/parity/index.js'

import { assertParity } from './compare.mjs'

const parityBinary = process.env.PARITY_BIN
const number = value => ({ kind: 'number', value })
const string = value => ({ kind: 'string', value })
const undef = { kind: 'undefined' }
const object = entries => ({
  kind: 'object',
  entries: entries.map(([name, value]) => ({ name, value })),
})

function runGo(request) {
  const result = spawnSync(parityBinary, ['parity.runtime'], {
    encoding: 'utf8',
    input: JSON.stringify(request),
  })
  assert.equal(result.status, 0, result.stderr)
  return JSON.parse(result.stdout)
}

function runOracle(request) {
  const restore = installParityRuntime({
    component: request.component,
    seed: request.seed,
    epochMs: request.epochMs,
  })
  const result = request.calls.map(call => {
    if (call.kind === 'rng')
      return float64Hex(parity.rng.next(call.name, () => -1))
    if (call.kind === 'uuid')
      return parity.ids.uuid(call.name, () => 'fallback')
    if (call.kind === 'iso')
      return parity.clock.iso(call.site, () => 'fallback')
    return parity.clock.year(call.site, () => -1)
  })
  restore()
  return result
}

function decode(wire) {
  if (wire.kind === 'number') {
    if (wire.value === 'NaN') return NaN
    if (wire.value === 'Infinity') return Infinity
    if (wire.value === '-Infinity') return -Infinity
    if (wire.value === '-0') return -0
    return wire.value
  }
  if (wire.kind === 'undefined') return undefined
  if (wire.kind === 'string') return wire.value
  const result = {}
  for (const entry of wire.entries) result[entry.name] = decode(entry.value)
  return result
}

/** Compares 1,000 exact draws, stream isolation, and a perturbed seed. */
test('Mulberry32 production differential has independent teeth', () => {
  assert.equal(process.versions.node, '22.23.2')
  const calls = Array.from({ length: 1000 }, () => ({ kind: 'rng', name: 'a' }))
  const request = { operation: 'scenario', component: 'common', seed: 42,
    epochMs: 1709247845678, calls }
  const oracle = runOracle(request)
  assertParity('1,000 Mulberry32 draws', runGo(request), oracle)

  const interleaved = { ...request, calls: calls.flatMap(() => [
    { kind: 'rng', name: 'a' }, { kind: 'rng', name: 'b' },
  ]) }
  const streams = runOracle(interleaved)
  assertParity('interleaved Mulberry32 draws', runGo(interleaved), streams)
  assertParity('stream a isolation', streams.filter((_, index) => index % 2 === 0),
    oracle)

  const perturbed = runOracle({ ...request, seed: 43 })
  assert.throws(
    () => assertParity('seed perturbation', perturbed, oracle),
    /seed perturbation parity mismatch/,
  )
})

/** Compares metadata time progression and UTC year extraction. */
test('metadata clock production differential', () => {
  const request = {
    operation: 'scenario',
    component: 'common',
    seed: 42,
    epochMs: 1709247845678,
    calls: [
      { kind: 'iso', site: 'created' },
      { kind: 'year', site: 'copyright' },
      { kind: 'iso', site: 'updated' },
    ],
  }
  const oracle = runOracle(request)
  assertParity('metadata clock Go', runGo(request), oracle)
  assertParity('metadata clock golden', oracle,
    ['2024-02-29T23:04:05.678Z', 2024, '2024-02-29T23:04:05.680Z'])
})

/** Compares UUID bytes, version, variant, and named-stream isolation. */
test('deterministic UUID production differential', () => {
  const uuidCalls = Array.from({ length: 20 }, () => ({ kind: 'uuid', name: 'ids' }))
  const request = { operation: 'scenario', component: 'common', seed: 42,
    epochMs: 0, calls: uuidCalls }
  const oracle = runOracle(request)
  assertParity('UUID Go', runGo(request), oracle)
  for (const uuid of oracle) {
    assert.match(uuid,
      /^[0-9a-f]{8}-[0-9a-f]{4}-4[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$/)
  }
  const interleaved = runOracle({ ...request, calls: uuidCalls.flatMap(() => [
    { kind: 'uuid', name: 'ids' }, { kind: 'uuid', name: 'other' },
  ]) })
  assertParity('UUID stream isolation',
    interleaved.filter((_, index) => index % 2 === 0), oracle)
})

/** Compares canonical special values, astral keys, and integer keys. */
test('canonical JSON production differential', () => {
  const value = object([
    ['😀', string('astral')], ['2', number('-0')], ['1', number('NaN')],
    ['01', undef], ['z', number('Infinity')], ['a', number('-Infinity')],
  ])
  const oracle = { json: canonicalJSON(decode(value)) }
  assertParity('canonical JSON Go',
    runGo({ operation: 'canonical', value }), oracle)
})

/** Compares exact canonical header and record JSONL bytes. */
test('trace JSONL production differential', () => {
  const header = {
    schema: traceSchema,
    kind: 'header',
    run: 'run-1',
    role: 'oracle',
    component: 'common',
    fixture: 'fixture.json',
    fixtureSha256: 'abc',
    commit: 'deadbeef',
    epochMs: 1709247845678,
    seed: 42,
  }
  const data = object([['score', number('-0')], ['missing', undef]])
  const event = {
    component: 'common',
    site: 'query.prepare',
    key: 'query-1',
    phase: 'decision',
    data,
  }
  const buffer = new TraceBuffer(header)
  buffer.emit({ ...event, data: decode(data) })
  assertParity('trace bytes Go',
    runGo({ operation: 'trace', header, event }),
    { trace: buffer.toString() })
})
