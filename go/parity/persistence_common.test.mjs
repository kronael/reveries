import assert from 'node:assert/strict'
import { createHash as nodeHash } from 'node:crypto'
import { readFile } from 'node:fs/promises'
import { spawnSync } from 'node:child_process'
import test from 'node:test'

import { formatDate } from '../../packages/common/dist/format/format-date.js'
import { humanizeBytes } from '../../packages/common/dist/format/humanize-bytes.js'
import { humanizeDuration } from '../../packages/common/dist/format/humanize-duration.js'
import { createHash } from '../../packages/common/dist/utils/hash.js'
import { lruCache } from '../../packages/common/dist/utils/lru-cache.js'
import { serialize } from '../../packages/common/dist/utils/serialize.js'

import { assertParity } from './compare.mjs'

const parityBinary = process.env.PARITY_BIN
const number = value => ({ kind: 'number', value })
const string = value => ({ kind: 'string', value })
const bool = value => ({ kind: 'bool', value })
const nil = { kind: 'null' }
const undef = { kind: 'undefined' }
const hole = { kind: 'hole' }
const stringUnits = units => ({ kind: 'stringUnits', units })
const array = values => ({ kind: 'array', values })
const object = entries => ({
  kind: 'object',
  entries: entries.map(([name, value]) => ({ name, value })),
})

function decode(wire) {
  if (wire.kind === 'number') {
    if (wire.value === 'NaN') return NaN
    if (wire.value === 'Infinity') return Infinity
    if (wire.value === '-Infinity') return -Infinity
    if (wire.value === '-0') return -0
    return wire.value
  }
  if (wire.kind === 'string') return wire.value
  if (wire.kind === 'stringUnits') return String.fromCharCode(...wire.units)
  if (wire.kind === 'bool') return wire.value
  if (wire.kind === 'null') return null
  if (wire.kind === 'undefined') return undefined
  if (wire.kind === 'array') {
    const result = new Array(wire.values.length)
    wire.values.forEach((value, index) => {
      if (value.kind !== 'hole') result[index] = decode(value)
    })
    return result
  }
  const result = {}
  for (const entry of wire.entries) result[entry.name] = decode(entry.value)
  return result
}

function runGo(component, request) {
  const result = spawnSync(parityBinary, [component], {
    encoding: 'utf8',
    input: JSON.stringify(request),
  })
  assert.equal(result.status, 0, result.stderr)
  return JSON.parse(result.stdout)
}

const formatCases = [
  [{ operation: 'bytes', value: number(0.5) }, '1B'],
  [{ operation: 'bytes', value: number(-2.5) }, '-3B'],
  [{ operation: 'bytes', value: number(786) }, '786B'],
  [{ operation: 'bytes', value: number(786.5) }, '0.8KB'],
  [{ operation: 'bytes', value: number(805376) }, '0.8MB'],
  [{ operation: 'bytes', value: number('NaN') }, 'NaNB'],
  [{ operation: 'bytes', value: number('Infinity') }, 'InfinityPB'],
  [{ operation: 'duration', value: number(-0.5) }, '-1:-1'],
  [{ operation: 'duration', value: number(59.5) }, '00:60'],
  [{ operation: 'duration', value: number(3600) }, '00:00'],
  [{ operation: 'duration', value: number(3600.1) }, '1:00:00'],
  [{ operation: 'duration', value: number('NaN') }, 'NaN:NaN'],
  [{ operation: 'duration', value: number('Infinity') }, 'Infinity:NaN:NaN'],
  [{
    operation: 'date',
    format: '%Y|%y|%m|%b|%d|%H|%M|%S|%Q',
    value: string('2024-02-29T23:04:05.678Z'),
  }, '2024|24|02|Feb|29|23|04|05|%Q'],
  [{ operation: 'date', format: '%Y-%m-%d', value: string('2024-02-30') },
    '2024-03-01'],
  [{ operation: 'date', format: '%Y|%y|%b|%S', value: string('invalid') },
    'NaN|N|undefined|NaN'],
  [{ operation: 'date', format: '%Y', value: number(0) }, 'Unkown'],
  [{ operation: 'date', format: '%Y-%m-%d', value: bool(true) },
    '1970-01-01'],
]

const serializeCases = [
  [object([['b', number(1)], ['a', number(2)]]), undefined,
    '{"a":2,"b":1}'],
  [object([['2', string('two')], ['10', string('ten')],
    ['01', string('zero-one')], ['a', number(1)]]), undefined,
  '{"01":"zero-one","10":"ten","2":"two","a":1}'],
  [object([['｡', number(1)], ['𐀀', number(2)], ['z', number(3)]]),
    undefined, '{"z":3,"𐀀":2,"｡":1}'],
  [object([['u', undef], ['n', number('NaN')],
    ['p', number('Infinity')], ['z', number('-0')],
    ['s', stringUnits([0xd800])]]), undefined,
  '{"n":null,"p":null,"s":"\\ud800","u":null,"z":0}'],
  [array([number(1), hole, undef, nil, number('NaN'), number('-0'),
    stringUnits([0xd800])]), undefined,
  '[1,,null,null,null,0,"\\ud800"]'],
  [object([['a', object([['hash', string('x')], ['v', number(2)]])],
    ['hash', string('root')]]), ['a.hash', 'hash'], '{"a":{"v":2}}'],
  [object([['quote', object([['a"b', number(1)]])]]), undefined,
    '{"quote":{"a"b":1}}'],
]

function oracleFormat(request) {
  const value = decode(request.value)
  if (request.operation === 'bytes')
    return { formatted: humanizeBytes(value) }
  if (request.operation === 'duration')
    return { formatted: humanizeDuration(value) }
  return { formatted: formatDate(request.format, value) }
}

function oracleLRU(request) {
  let loads = 0
  const cache = lruCache(
    item => item.key,
    (item, callback) => {
      loads++
      if (item.error) callback(new Error(item.error))
      else callback(null, decode(item.load))
    },
    request.size,
  )
  const items = []
  for (const operation of request.operations) {
    if (operation.operation === 'clear') {
      cache.clear()
      items.push({ clear: true })
    } else {
      cache.getItem(operation, (error, data) => {
        items.push({ error: error?.message ?? null, data: error ? null : data })
      })
    }
  }
  return { loads, items }
}

/** Verifies every imported oracle file is production-built and hash-pinned. */
test('persistence common production oracle is pinned', async () => {
  assert.equal(process.versions.node, '22.23.2')
  const files = [
    ['format/format-date.js', 'afd71e3531c4fad5d9350e6b2b26faaf270439ecc5a045668130a593be134c62'],
    ['format/humanize-bytes.js', 'cc2db788f35ed28b2ee9f5ba72784412e7f773a660a6213496f495b179a39a15'],
    ['format/humanize-duration.js', '22afac88aa3488f08bf652f7a0c36d8eb93037877adae95ee91acb7233b3c5ac'],
    ['format/index.js', 'b1b9068e00da07d5fe156a8afa9c158a4d0ba1124ab99eb52826be4a0f8f4289'],
    ['utils/hash.js', 'a9748e91f79a40b24a4473336e75a8d716e4d8284632668735a41265a2f4b527'],
    ['utils/serialize.js', 'f5020ff31adc1f57e99b8a8986404fadb49eb27c1d1b1de7f44cf77dbe6460e6'],
    ['utils/lru-cache.js', '55b277bda7204a93b7638d1748451cb804235c6693da06498028795f204e958c'],
  ]
  for (const [path, expected] of files) {
    const source = await readFile(new URL(`../../packages/common/dist/${path}`, import.meta.url))
    assert.equal(nodeHash('sha256').update(source).digest('hex'), expected)
  }
})

/** Verifies exact JS formatting boundaries and the Go subprocess results. */
test('format production differential', () => {
  for (const [request, formatted] of formatCases) {
    const oracle = oracleFormat(request)
    assertParity(`format golden ${JSON.stringify(request)}`, oracle, { formatted })
    assertParity(`format Go ${JSON.stringify(request)}`, runGo('common.format', request), oracle)
  }
})

/** Verifies SHA-1 uses Node string encoding and matches the Go implementation. */
test('hash production differential', () => {
  const cases = [
    [{ value: 'HomeGallery' }, 'HomeGallery', '6f0cb378270c4aad9772e77e9f742e28624b94a6'],
    [{ value: '' }, '', 'da39a3ee5e6b4b0d3255bfef95601890afd80709'],
    [{ value: 'reverie 🌌' }, 'reverie 🌌', '2983953f2f63d72457df4177ece5adeb7d8fec0a'],
    [{ bytes: [97, 255, 98] }, 'a�b', 'c3693aea616c886c93746deab3d42921ca20f04e'],
    [{ bytes: [255, 254] }, '��', '8750ec9ddfe293cd1dc39b4245c21c270f8f52b7'],
    [{ bytes: [226, 130] }, '�', '9bdb77276c1852e1fb067820472812fcf6084024'],
    [{ bytes: [237, 160, 128] }, '���', 'a56926fdbd56864a45596c119cb833dda455c8aa'],
    [{ bytes: [240, 159, 140, 140] }, '🌌', '84d497769e530da0ceb8ae4e336154e820b4c701'],
  ]
  for (const [request, expectedValue, expected] of cases) {
    const value = request.bytes ? Buffer.from(request.bytes).toString('utf8') : request.value
    assert.equal(value, expectedValue)
    const oracle = { hash: createHash(value) }
    assertParity(`hash golden ${value}`, oracle, { hash: expected })
    assertParity(`hash Go ${value}`, runGo('common.hash', request), oracle)
  }
})

/** Verifies sorted objects, excludes, undefined, holes, and UTF-16 strings. */
test('serialize production differential', () => {
  for (const [value, excludes, serialized] of serializeCases) {
    const request = { value, excludes }
    const oracle = { serialized: serialize(decode(value), excludes) }
    assertParity(`serialize golden ${JSON.stringify(value)}`, oracle, { serialized })
    assertParity(`serialize Go ${JSON.stringify(value)}`, runGo('common.serialize', request), oracle)
  }

  const nativeRequest = { operation: 'native' }
  const nativeOracle = serialize({
    date: '2024-01-01',
    id: 'media',
    hash: 'old',
    size: 9007199254740993,
    count: 7,
    details: {},
    files: [{ index: 1, name: 'photo.jpg' }],
    labels: { place: 'beach' },
    optional: null,
  }, { hash: true })
  assertParity('serialize native Go', runGo('common.serialize', nativeRequest), {
    serialized: nativeOracle,
  })
})

/** Verifies eviction, zero capacity, falsy reloads, errors, and clear behavior. */
test('LRU production differential', () => {
  const requests = [
    { size: 2, operations: [
      { key: 'a', load: string('A') }, { key: 'b', load: string('B') },
      { key: 'a', load: string('unused') }, { key: 'c', load: string('C') },
      { key: 'b', load: string('B2') },
    ] },
    { size: 0, operations: [
      { key: 'a', load: string('A') }, { key: 'b', load: string('B') },
      { key: 'a', load: string('A2') },
    ] },
    { size: 2, operations: [
      { key: 'f', load: bool(false) }, { key: 'f', load: bool(true) },
      { key: 'f', load: string('unused') }, { key: 'e', error: 'boom' },
      { key: 'e', load: string('E') }, { operation: 'clear' },
      { key: 'f', load: string('F') },
    ] },
  ]
  for (const request of requests) {
    const oracle = oracleLRU(request)
    assertParity('LRU Go', runGo('common.lru', request), oracle)
  }
})

/** Verifies the shared comparator rejects a persistence-output perturbation. */
test('persistence parity comparator has teeth', () => {
  assert.throws(
    () => assertParity('perturbed serialize', { serialized: '{}' },
      { serialized: '{"a":1}' }),
    /perturbed serialize parity mismatch/,
  )
})
