import assert from 'node:assert/strict'
import { createHash } from 'node:crypto'
import { readFile } from 'node:fs/promises'
import { spawnSync } from 'node:child_process'
import { Readable } from 'node:stream'
import { pipeline } from 'node:stream/promises'
import test from 'node:test'

import {
  each,
  filter,
  flatten,
  group,
  limit,
  map,
  noop,
  purge,
  skip,
  sort,
  toList,
  write,
} from '../../packages/stream/dist/index.js'

import { assertParity } from './compare.mjs'

const parityBinary = process.env.PARITY_BIN
const nil = { kind: 'null' }
const undef = { kind: 'undefined' }
const hole = { kind: 'hole' }
const bool = value => ({ kind: 'bool', value })
const number = value => ({ kind: 'number', value })
const string = value => ({ kind: 'string', value })
const array = values => ({ kind: 'array', values })
const object = entries => ({
  kind: 'object',
  entries: entries.map(([name, value]) => ({ name, value })),
})
const item = (id, value = string(id), key = '') => ({ id, key, value })

function decode(value) {
  if (value.kind === 'null') return null
  if (value.kind === 'undefined' || value.kind === 'hole') return undefined
  if (value.kind === 'bool' || value.kind === 'string') return value.value
  if (value.kind === 'number') {
    if (value.value === 'NaN') return NaN
    if (value.value === 'Infinity') return Infinity
    if (value.value === '-Infinity') return -Infinity
    return value.value
  }
  if (value.kind === 'array') return value.values.map(decode)
  return Object.fromEntries(value.entries.map(entry => [entry.name, decode(entry.value)]))
}

function decodeEntry(entry) {
  return { id: entry.id, key: entry.key, value: decode(entry.value) }
}

function label(value) {
  if (value === undefined) return 'undefined'
  if (value && typeof value === 'object' && 'id' in value) return value.id
  return String(value)
}

function errorName(error) {
  return error.code || error.name
}

function runGo(request) {
  const result = spawnSync(parityBinary, ['stream.sync'], {
    encoding: 'utf8',
    input: JSON.stringify(request),
  })
  assert.equal(result.status, 0, result.stderr)
  return JSON.parse(result.stdout)
}

async function collect(transform, input, trace = []) {
  const output = []
  transform.on('data', value => {
    const valueLabel = label(value)
    output.push(valueLabel)
    trace.push(`push:${valueLabel}`)
  })
  const result = { output, trace }
  try {
    await pipeline(Readable.from(input), transform)
  } catch (error) {
    result.error = errorName(error)
  }
  return result
}

async function oracle(request) {
  const entries = request.entries.map(decodeEntry)
  if (request.operation === 'map') {
    let first = true
    const mapper = request.mode === 'undefined' ? () => undefined
      : request.mode === 'null' ? () => null
        : request.mode === 'nullFirst' ? value => {
          if (!first) return value
          first = false
          return null
        } : value => value
    return collect(map(mapper), entries)
  }
  if (request.operation === 'filter') {
    return collect(filter(entry => entry.value), entries)
  }
  if (request.operation === 'each') {
    const trace = []
    return collect(each(entry => trace.push(`callback:${entry.id}`)), entries, trace)
  }
  if (request.operation === 'flatten') {
    const values = request.entries.map(entry => {
      if (!entry.array) return decodeEntry(entry)
      const result = new Array(entry.entries.length)
      entry.entries.forEach((nested, index) => {
        if (nested.value.kind === 'hole') return
        if (nested.value.kind === 'null' || nested.value.kind === 'undefined') {
          result[index] = decode(nested.value)
          return
        }
        result[index] = decodeEntry(nested)
      })
      return result
    })
    return collect(flatten(), values)
  }
  if (request.operation === 'limit' || request.operation === 'skip') {
    let amount
    if (request.amountKind === 'bigint') amount = 1n
    else if (request.amountKind === 'symbol') amount = Symbol('amount')
    else amount = decode(request.amount)
    let transform
    try {
      transform = request.operation === 'limit' ? limit(amount) : skip(amount)
    } catch (error) {
      return { error: error.name }
    }
    return collect(transform, entries)
  }
  if (request.operation === 'sort') {
    const input = entries
    let emitted
    const transform = sort(entry => entry.value, request.reverse)
    transform.on('data', value => { emitted = value })
    await pipeline(Readable.from([input]), transform)
    return {
      input: input.map(entry => entry.id),
      output: [emitted.map(entry => entry.id)],
      sameList: emitted === input,
    }
  }
  if (request.operation === 'group') {
    if (request.entries.some(entry => entry.key === 'constructor')) {
      const source = `
        import { Readable } from 'node:stream'
        import { pipeline } from 'node:stream/promises'
        const { group } = await import(process.env.STREAM_MODULE)
        const entries = JSON.parse(process.env.STREAM_INPUT)
        await pipeline(Readable.from(entries), group({ keyFn: entry => entry.key }))
      `
      const result = spawnSync(process.execPath, ['--input-type=module', '-e', source], {
        encoding: 'utf8',
        env: {
          ...process.env,
          STREAM_INPUT: JSON.stringify(entries),
          STREAM_MODULE: new URL('../../packages/stream/dist/group.js', import.meta.url).href,
        },
      })
      assert.notEqual(result.status, 0)
      assert.match(result.stderr, /TypeError/)
      return { error: 'TypeError' }
    }
    const maxCount = decode(request.maxCount)
    const output = []
    const transform = group({
      keyFn: entry => entry.key,
      eager: request.eager,
      maxCount,
    })
    transform.on('data', values => output.push(values.map(value => value.id)))
    await pipeline(Readable.from(entries), transform)
    return { groups: output }
  }
  if (request.operation === 'collect') {
    const output = []
    const transform = toList()
    transform.on('data', values => output.push(values.map(value => value.id)))
    await pipeline(Readable.from(entries), transform)
    return { output }
  }
  if (request.operation === 'noop' || request.operation === 'purge') {
    return collect(request.operation === 'noop' ? noop() : purge(), entries)
  }
  const trace = []
  await pipeline(
    Readable.from(entries),
    write(entry => trace.push(`callback:${entry.id}`)),
  )
  return { trace }
}

/** Verifies every synchronous-stage oracle is production-built and pinned. */
test('synchronous stream production oracle is pinned', async () => {
  assert.equal(process.versions.node, '22.23.2')
  const hashes = {
    'through.js': '30518591487705e1b40c8f43f8972479bd6e89b8a778e20676afbb11991fce1e',
    'map.js': '3648bbb9626fec5938f772904e4fe93652f5dbad1b721668bccf7168ad1cef85',
    'filter.js': '7508954d1ed0ddf4e7c506863d6dd43f140d128dc3c2122feb7f25776af4a723',
    'each.js': '406c2505b900a704ce6e246e4bdfb53f477cddb8c84837c2b9eebbb393ade16b',
    'flatten.js': 'f7aff6afd570f529907e36f5ee02e013243ed3274d4aaf12dfa7cfeeb83f6ecb',
    'group.js': 'a0b0f0cac48bc39009032a298c25438e050288cd282e602ae8d55b2835a1b00a',
    'limit.js': '2f7ba65c417dae9055cad204e0e407ef3964bc3936cbfbd1e082baea18019525',
    'skip.js': '3f7f7a172b6f39d1b58261f06adbeb87868da6de64a25c94c50b8a86b47df950',
    'sort.js': '6312ce9153e537c6eff45c42947ac1d85ad2b1a42b0daeb60d1dc1f99080abac',
    'to-list.js': '907f8c889d494f69ef36e87dfb35f37450e781a7a86a815266ed2983427ef613',
    'write.js': '8e2b8d016ad47dbdda0ca923ccaf0f8516b4a7871dfa6a581d83f7c87ddc3628',
    'noop.js': 'a0d71b14dad86998a3114a4c64c9b6bce18a5a03eb8af662609dfd9442c6f1d6',
    'purge.js': 'c3e961bdec8a380e1e8066176c9f060e4f385e3fd1b537bf0cdeae7c9fbd2029',
  }
  for (const [path, expected] of Object.entries(hashes)) {
    const source = await readFile(
      new URL(`../../packages/stream/dist/${path}`, import.meta.url),
    )
    assert.equal(createHash('sha256').update(source).digest('hex'), expected)
  }
})

/** Verifies mapping, truthiness, callback order, and null/undefined behavior. */
test('basic synchronous stages production differential', async () => {
  const truthyEntries = [
    item('false', bool(false)), item('zero', number(0)), item('empty', string('')),
    item('null', nil), item('undefined', undef), item('nan', number('NaN')),
    item('array', array([])), item('object', object([])), item('text', string('x')),
  ]
  const requests = [
    { operation: 'map', mode: 'identity', entries: [item('a'), item('b')] },
    { operation: 'map', mode: 'undefined', entries: [item('a')] },
    { operation: 'map', mode: 'null', entries: [item('a'), item('b')] },
    { operation: 'map', mode: 'nullFirst', entries: [item('a'), item('b')] },
    { operation: 'filter', entries: truthyEntries },
    { operation: 'each', entries: [item('a'), item('b')] },
    { operation: 'noop', entries: [item('a'), item('b')] },
    { operation: 'purge', entries: [item('a'), item('b')] },
    { operation: 'write', entries: [item('a'), item('b')] },
  ]
  for (const request of requests) {
    const expected = await oracle(request)
    assertParity(`${request.operation} Go`, runGo(request), expected)
  }
})

/** Verifies array expansion, holes, undefined, and null-as-EOF. */
test('flatten production differential', async () => {
  const requests = [
    { operation: 'flatten', entries: [
      { id: 'array', value: undef, array: true, entries: [
        item('a'), item('hole', hole), item('c'),
      ] },
      item('single'),
    ] },
    { operation: 'flatten', entries: [
      { id: 'array', value: undef, array: true, entries: [
        item('a'), item('null', nil), item('c'),
      ] },
    ] },
  ]
  for (const request of requests) {
    assertParity('flatten Go', runGo(request), await oracle(request))
  }
})

/** Verifies unary-plus boundaries and typed BigInt/Symbol rejection. */
test('limit and skip production differential', async () => {
  const entries = [item('0'), item('1'), item('2'), item('3')]
  const amounts = [
    number(0), number(-1), number(1.5), number('NaN'), number('Infinity'),
    string('2'), nil, bool(true), object([]),
  ]
  for (const operation of ['limit', 'skip']) {
    for (const amount of amounts) {
      const request = { operation, amount, entries }
      assertParity(`${operation} Go ${JSON.stringify(amount)}`,
        runGo(request), await oracle(request))
    }
    for (const amountKind of ['bigint', 'symbol']) {
      const request = { operation, amountKind, amount: nil, entries }
      assertParity(`${operation} Go ${amountKind}`,
        runGo(request), await oracle(request))
    }
  }
})

/** Verifies input mutation, stable equality, reverse, and UTF-16 ordering. */
test('sort production differential', async () => {
  const requests = [
    { operation: 'sort', entries: [
      item('C', number(1)), item('B', number(1)), item('A', number(1)),
    ] },
    { operation: 'sort', reverse: true, entries: [
      item('one', number(1)), item('three', number(3)), item('two', number(2)),
    ] },
    { operation: 'sort', entries: [
      item('unicode-high', string('｡')),
      item('astral', string('𐀀')),
      item('ascii', string('z')),
    ] },
  ]
  for (const request of requests) {
    assertParity('sort Go', runGo(request), await oracle(request))
  }
})

/** Verifies eager and max-count flushes plus JavaScript object-key order. */
test('group production differential', async () => {
  const base = [
    item('ten', string('ten'), '10'), item('two', string('two'), '2'),
    item('a', string('a'), 'a'), item('two-2', string('two-2'), '2'),
  ]
  const requests = [
    { operation: 'group', entries: base, maxCount: nil },
    { operation: 'group', eager: true, entries: [
      item('empty', string(''), ''), item('b', string(''), 'b'),
      item('c', string(''), 'c'),
    ], maxCount: nil },
    { operation: 'group', entries: [
      item('a1', string(''), 'a'), item('b', string(''), 'b'),
      item('a2', string(''), 'a'),
    ], maxCount: string('2') },
    { operation: 'group', entries: base, maxCount: number(1.5) },
    { operation: 'group', entries: base, maxCount: number('NaN') },
    { operation: 'group', entries: base, maxCount: number('Infinity') },
  ]
  for (const request of requests) {
    assertParity('group Go', runGo(request), await oracle(request))
  }

  const request = {
    operation: 'group', entries: [item('bad', string(''), 'constructor')],
    maxCount: nil,
  }
  const expected = await oracle(request)
  assert.deepEqual(expected, { error: 'TypeError' })
  assertParity('prototype group Go', runGo(request), expected)
})

/** Verifies collect emits one list even for empty input. */
test('collect production differential', async () => {
  for (const entries of [[], [item('a'), item('b')]]) {
    const request = { operation: 'collect', entries }
    assertParity('collect Go', runGo(request), await oracle(request))
  }
})

/** Verifies the comparator rejects a stream ordering perturbation. */
test('synchronous stream comparator has teeth', () => {
  assert.throws(
    () => assertParity('perturbed stream', { output: ['a', 'b'] },
      { output: ['b', 'a'] }),
    /perturbed stream parity mismatch/,
  )
})
