import t from 'tap'

import { canonicalJSON, float64Hex, undefinedValue } from './canonical.js'
import { installParityRuntime, parity } from './runtime.js'
import { traceSchema, TraceBuffer } from './trace.js'

/** Preserves live behavior with one fallback call and no trace side effect. */
t.test('live runtime is an exact no-op boundary', t => {
  let calls = 0
  const fallback = <T>(value: T): (() => T) => () => {
    calls++
    return value
  }
  t.equal(parity.clock.iso('clock', fallback('live')), 'live')
  t.equal(parity.clock.year('year', fallback(2026)), 2026)
  t.equal(parity.rng.next('rng', fallback(0.25)), 0.25)
  t.equal(parity.ids.uuid('id', fallback('uuid')), 'uuid')
  parity.trace.emit('site', 'key', 'effect', { ignored: true })
  t.equal(calls, 4)
  t.end()
})

/** Pins deterministic clock order, stream isolation, and UUID bit fields. */
t.test('deterministic runtime providers', t => {
  const restore = installParityRuntime({
    component: 'common',
    seed: 42,
    epochMs: 1709247845678,
  })
  t.equal(parity.clock.iso('created', () => 'unused'),
    '2024-02-29T23:04:05.678Z')
  t.equal(parity.clock.year('year', () => -1), 2024)
  const first = float64Hex(parity.rng.next('alpha', () => -1))
  parity.rng.next('beta', () => -1)
  const second = float64Hex(parity.rng.next('alpha', () => -1))
  restore()

  const restoreReplay = installParityRuntime({
    component: 'common',
    seed: 42,
    epochMs: 1709247845678,
  })
  t.equal(float64Hex(parity.rng.next('alpha', () => -1)), first)
  t.equal(float64Hex(parity.rng.next('alpha', () => -1)), second)
  const uuid = parity.ids.uuid('ids', () => 'unused')
  t.equal(uuid[14], '4')
  t.match(uuid[19], /^[89ab]$/)
  restoreReplay()
  t.end()
})

/** Pins canonical special values and JavaScript property ordering. */
t.test('canonical JSON bytes', t => {
  const value = {
    '\ud83d\ude00': 'astral',
    2: -0,
    1: NaN,
    '01': undefinedValue,
    z: Infinity,
    a: -Infinity,
  }
  t.equal(canonicalJSON(value),
    '{"1":{"$f64":"7ff8000000000000"},' +
    '"2":{"$f64":"8000000000000000"},' +
    '"01":{"$undefined":true},' +
    '"a":{"$f64":"fff0000000000000"},' +
    '"z":{"$f64":"7ff0000000000000"},"😀":"astral"}')
  t.end()
})

/** Pins canonical header and record JSONL framing. */
t.test('trace buffer bytes', t => {
  const buffer = new TraceBuffer({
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
  })
  buffer.emit({
    component: 'common',
    site: 'query.prepare',
    key: 'query-1',
    phase: 'decision',
    data: { score: -0, missing: undefinedValue },
  })
  const lines = buffer.toString().split('\n')
  t.equal(lines.length, 3)
  t.match(lines[0], /"kind":"header"/)
  t.match(lines[1], /"seq":{"\$f64":"0000000000000000"}/)
  t.equal(lines[2], '')
  t.end()
})
