import assert from 'node:assert/strict'
import { createHash } from 'node:crypto'
import { hostname } from 'node:os'
import { readFile } from 'node:fs/promises'
import { spawnSync } from 'node:child_process'
import test from 'node:test'

import { assertParity } from './compare.mjs'

const clockMS = 1709247845678
const RealDate = Date
class FixedDate extends RealDate {
  constructor(...arguments_) {
    super(...(arguments_.length ? arguments_ : [clockMS]))
  }

  static now() {
    return clockMS
  }
}
globalThis.Date = FixedDate

const { default: Logger } = await import('../../packages/logger/dist/node.js')
const parityBinary = process.env.PARITY_BIN

function wire(value) {
  if (value === undefined) return { kind: 'undefined' }
  if (value === null) return { kind: 'null' }
  if (typeof value === 'boolean') return { kind: 'bool', value }
  if (typeof value === 'string') return { kind: 'string', value }
  if (typeof value === 'number') {
    let encoded = value
    if (Number.isNaN(value)) encoded = 'NaN'
    else if (value === Infinity) encoded = 'Infinity'
    else if (value === -Infinity) encoded = '-Infinity'
    else if (Object.is(value, -0)) encoded = '-0'
    return { kind: 'number', value: encoded }
  }
  if (Array.isArray(value)) return { kind: 'array', values: value.map(wire) }
  return {
    kind: 'object',
    entries: Object.entries(value).map(([name, item]) => ({
      name,
      value: wire(item),
    })),
  }
}

function fields(entries) {
  return entries.map(([name, value]) => ({ name, value: wire(value) }))
}

function option(kind, values = {}) {
  return {
    kind,
    string: values.string ?? '',
    fields: fields(values.fields ?? []),
  }
}

function argument(kind, values = {}) {
  return {
    kind,
    string: values.string ?? '',
    number: wire(values.number ?? 0),
    fields: fields(values.fields ?? []),
    error: values.error ?? null,
  }
}

const teethText = 'control\u0001 quote" slash\\ astral 🌌 separators \u2028\u2029'
const request = {
  clockMS,
  pid: 4242,
  hostname: 'host',
  destinations: [10, 30, 50, 60],
  options: [
    option('null'),
    option('string', { string: 'child' }),
    option('object', { fields: [['module', 'bound'], ['z', 1]] }),
    option('number'),
    option('null'),
    option('undefined'),
  ],
  calls: [
    ...[
      [10, 'trace'], [20, 'debug'], [30, 'info'],
      [40, 'warn'], [50, 'error'], [60, 'fatal'],
    ].map(([level, message]) => ({
      target: 0,
      level,
      arguments: [argument('string', { string: message })],
    })),
    {
      target: 2,
      level: 30,
      arguments: [
        argument('object', { fields: [
          ['level', 60],
          ['module', 'event'],
          ['a', 1],
          ['z', 2],
          ['levelName', 'event-level'],
          ['teeth', teethText],
          ['negativeZero', -0],
          ['nan', NaN],
          ['positiveInfinity', Infinity],
          ['negativeInfinity', -Infinity],
          ['smallExponent', 1e-7],
          ['smallDecimal', 1e-6],
          ['largeDecimal', 1e20],
          ['largeExponent', 1e21],
        ] }),
        argument('string', { string: 'collision' }),
      ],
    },
    {
      target: 0,
      level: 30,
      arguments: [
        argument('number', { number: clockMS - 125 }),
        argument('string', { string: 'elapsed' }),
      ],
    },
    {
      target: 0,
      level: 30,
      arguments: [
        argument('number', { number: 0 }),
        argument('string', { string: 'zero' }),
      ],
    },
    {
      target: 0,
      level: 30,
      arguments: [
        argument('number', { number: NaN }),
        argument('string', { string: 'nan' }),
      ],
    },
    {
      target: 0,
      level: 30,
      arguments: [
        argument('number', { number: Infinity }),
        argument('string', { string: 'infinity' }),
      ],
    },
    { target: 0, level: 30, arguments: [argument('number', { number: 123 })] },
    { target: 0, level: 30, arguments: [argument('null')] },
    { target: 0, level: 30, arguments: [argument('undefined')] },
    {
      target: 0,
      level: 50,
      arguments: [argument('error', { error: {
        type: 'Error',
        message: 'alone',
        stack: 'Error: alone\n    at lone.js:1:1',
      } })],
    },
    {
      target: 0,
      level: 50,
      arguments: [
        argument('error', { error: {
          type: 'Error',
          message: 'paired',
          stack: 'Error: paired\n    at pair.js:2:2',
        } }),
        argument('string', { string: 'explicit' }),
      ],
    },
    {
      target: 0,
      level: 40,
      arguments: [
        argument('object', { fields: [
          ['message', 'plain'],
          ['stack', 'plain\nline'],
          ['code', 'E_PLAIN'],
        ] }),
        argument('string', { string: 'plain explicit' }),
      ],
    },
    {
      target: 0,
      level: 30,
      arguments: [argument('null'), argument('string', { string: 'message' })],
    },
    {
      target: 0,
      level: 30,
      arguments: [
        argument('undefined'),
        argument('string', { string: 'message' }),
      ],
    },
  ],
}

function decodeWire(value) {
  switch (value.kind) {
    case 'undefined': return undefined
    case 'null': return null
    case 'bool':
    case 'string': return value.value
    case 'number':
      if (value.value === 'NaN') return NaN
      if (value.value === 'Infinity') return Infinity
      if (value.value === '-Infinity') return -Infinity
      if (value.value === '-0') return -0
      return value.value
    case 'array': return value.values.map(decodeWire)
    case 'object': return Object.fromEntries(
      value.entries.map(entry => [entry.name, decodeWire(entry.value)]),
    )
    default: throw new Error(`unknown wire kind ${value.kind}`)
  }
}

function decodeFields(values) {
  return Object.fromEntries(values.map(field => [field.name, decodeWire(field.value)]))
}

function decodeOption(value) {
  if (value.kind === 'string') return value.string
  if (value.kind === 'object') return decodeFields(value.fields)
  if (value.kind === 'number') return 42
  if (value.kind === 'null') return null
  return undefined
}

function decodeArgument(value) {
  if (value.kind === 'string') return value.string
  if (value.kind === 'number') return decodeWire(value.number)
  if (value.kind === 'object') return decodeFields(value.fields)
  if (value.kind === 'error') {
    const error = new Error(value.error.message)
    error.stack = value.error.stack
    return error
  }
  if (value.kind === 'null') return null
  return undefined
}

function errorText(error) {
  return `${error.name}: ${error.message}`
}

function base64Writes(values) {
  return values.map(value => Buffer.from(value).toString('base64'))
}

function normalizeLine(value) {
  return value
    .replace(`"pid":${process.pid}`, `"pid":${request.pid}`)
    .replace(
      `"hostname":${JSON.stringify(hostname())}`,
      `"hostname":${JSON.stringify(request.hostname)}`,
    )
}

function oracle() {
  const untouched = { calls: 0 }
  const preCalls = [
    () => Logger.add({ write() { untouched.calls++ } }),
    () => Logger.addPretty(untouched),
    () => Logger.addFile(untouched),
    () => Logger.addJson(untouched),
    () => Logger.mergeLog(untouched),
  ]
  const pre = {
    hasInstance: Logger.getInstance() !== undefined,
    addError: null,
  }
  for (const call of preCalls) assert.equal(call(), undefined)
  assert.equal(untouched.calls, 0)

  const loggers = []
  const factories = request.options.map(value => {
    try {
      const logger = Logger(decodeOption(value))
      loggers.push(logger)
      return {
        error: null,
        root: logger === Logger.getInstance(),
        bindings: Object.entries(logger.bindings()).map(([name, item]) => ({
          name,
          value: item,
        })),
      }
    } catch (error) {
      loggers.push(null)
      return { error: errorText(error), root: false, bindings: [] }
    }
  })

  const captures = request.destinations.map(level => ({ level, writes: [] }))
  for (const capture of captures) {
    Logger.add({
      level: capture.level,
      stream: { write(value) { capture.writes.push(normalizeLine(value)) } },
    })
  }
  const levelNames = new Map([
    [10, 'trace'], [20, 'debug'], [30, 'info'],
    [40, 'warn'], [50, 'error'], [60, 'fatal'],
  ])
  const calls = request.calls.map(call => {
    const arguments_ = call.arguments.map(decodeArgument)
    let error = null
    try {
      loggers[call.target][levelNames.get(call.level)](...arguments_)
    } catch (caught) {
      error = errorText(caught)
    }
    const mutations = arguments_.map((argument_, index) => {
      const kind = call.arguments[index].kind
      return kind === 'error' || kind === 'object' ? argument_?.stack ?? null : null
    })
    return { error, mutations }
  })
  return {
    pre,
    factories,
    calls,
    streams: captures.map(capture => ({
      level: capture.level,
      writes: base64Writes(capture.writes),
    })),
  }
}

function runGo() {
  const result = spawnSync(parityBinary, ['logging.structured'], {
    encoding: 'utf8',
    input: JSON.stringify(request),
  })
  assert.equal(result.status, 0, result.stderr)
  return JSON.parse(result.stdout)
}

const oracleResult = oracle()

test('structured logger production oracle is pinned', async () => {
  assert.equal(process.versions.node, '22.23.2')
  assert.equal(process.env.TZ, 'UTC')
  assert.equal(process.env.LANG, 'C.UTF-8')
  assert.equal(process.env.NODE_OPTIONS, '')
  const source = await readFile(
    new URL('../../packages/logger/dist/node.js', import.meta.url),
  )
  assert.equal(
    createHash('sha256').update(source).digest('hex'),
    '85135dbcad63d6e0f8c5208c56fc99ee4491845ced8a928ec02b7cd9d7ec5f6a',
  )
})

test('factory, bindings, levels, and thresholds match production', () => {
  assertParity('structured logger Go', runGo(), oracleResult)
  assert.deepEqual(oracleResult.factories, [
    { error: null, root: true, bindings: [] },
    { error: null, root: false, bindings: [{ name: 'module', value: 'child' }] },
    { error: null, root: false, bindings: [
      { name: 'module', value: 'bound' }, { name: 'z', value: 1 },
    ] },
    { error: null, root: false, bindings: [] },
    { error: 'Error: missing bindings for child Pino', root: false, bindings: [] },
    { error: 'Error: missing bindings for child Pino', root: false, bindings: [] },
  ])
  assert.deepEqual(
    oracleResult.streams.map(stream => stream.writes.length),
    [17, 15, 4, 1],
  )
})

test('ordered duplicate keys and encoder teeth match production', () => {
  const collision = Buffer.from(oracleResult.streams[0].writes[6], 'base64').toString()
  assert.equal(
    collision,
    '{"level":30,"time":"2024-02-29T23:04:05.678Z","pid":4242,' +
      '"hostname":"host","module":"bound","z":1,"levelName":"event-level",' +
      '"level":60,"module":"event","a":1,"z":2,' +
      '"teeth":"control\\u0001 quote\\" slash\\\\ ' +
      'astral 🌌 separators \u2028\u2029","negativeZero":0,"nan":null,' +
      '"positiveInfinity":null,"negativeInfinity":null,"smallExponent":1e-7,' +
      '"smallDecimal":0.000001,"largeDecimal":100000000000000000000,' +
      '"largeExponent":1e+21,"msg":"collision"}\n',
  )
})

test('duration, errors, mutation, and null failures match production', () => {
  assert.deepEqual(
    oracleResult.calls.slice(-2).map(call => call.error),
    [
      "TypeError: Cannot read properties of null (reading 'message')",
      "TypeError: Cannot read properties of undefined (reading 'message')",
    ],
  )
  assert.equal(oracleResult.calls[14].mutations[0], 'Error: alone\n    at lone.js:1:1')
  assert.deepEqual(
    oracleResult.calls[15].mutations[0],
    ['Error: paired', '    at pair.js:2:2'],
  )
  assert.deepEqual(oracleResult.calls[16].mutations[0], ['plain', 'line'])
})
