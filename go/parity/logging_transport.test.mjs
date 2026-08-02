import assert from 'node:assert/strict'
import { createHash } from 'node:crypto'
import { once } from 'node:events'
import { readFile } from 'node:fs/promises'
import { spawnSync } from 'node:child_process'
import { Readable } from 'node:stream'
import test from 'node:test'

import Logger from '../../packages/logger/dist/node.js'
import { mergeLogStream } from '../../packages/logger/dist/merge-log-stream.js'
import { Splitter } from '../../packages/logger/dist/utils/Splitter.js'

import { assertParity } from './compare.mjs'

const parityBinary = process.env.PARITY_BIN
const destinationLevels = [10, 30, 50, 60]
const captures = destinationLevels.map(level => ({ level, writes: [] }))
const rootLogger = Logger('transport-oracle')
for (const capture of captures) {
  Logger.add({
    level: capture.level,
    stream: {
      write(data) {
        capture.writes.push(Buffer.from(data))
      },
    },
  })
}

function bytes(value) {
  return [...Buffer.from(value)]
}

function base64(values) {
  return values.map(value => Buffer.from(value).toString('base64'))
}

function runGo(request) {
  const result = spawnSync(parityBinary, ['logging.transport'], {
    encoding: 'utf8',
    input: JSON.stringify(request),
  })
  assert.equal(result.status, 0, result.stderr)
  return JSON.parse(result.stdout)
}

function oracleSplit(request) {
  const splitter = new Splitter(request.separator)
  const lines = []
  for (const chunk of request.chunks) {
    splitter.append(Buffer.from(chunk))
    for (;;) {
      const next = splitter.next()
      if (next.done) break
      lines.push(next.value)
    }
  }
  return { lines: base64(lines) }
}

function captureStart() {
  return captures.map(capture => capture.writes.length)
}

function captureSince(start) {
  return {
    streams: captures.map((capture, index) => ({
      level: capture.level,
      writes: base64(capture.writes.slice(start[index])),
    })),
  }
}

function oracleRoute(request) {
  const start = captureStart()
  for (const chunk of request.chunks) {
    rootLogger.write(Buffer.from(chunk))
  }
  return captureSince(start)
}

async function oracleMerge(request) {
  const start = captureStart()
  const readable = Readable.from(request.chunks.map(chunk => Buffer.from(chunk)))
  const closed = once(readable, 'close')
  mergeLogStream(rootLogger, readable)
  await closed
  await new Promise(resolve => setImmediate(resolve))
  return captureSince(start)
}

/** Verifies every transport oracle is production-built and hash-pinned. */
test('logging transport production oracle is pinned', async () => {
  assert.equal(process.versions.node, '22.23.2')
  assert.equal(process.env.TZ, 'UTC')
  assert.equal(process.env.LANG, 'C.UTF-8')
  assert.equal(process.env.NODE_OPTIONS, '')
  const files = [
    ['node.js', '85135dbcad63d6e0f8c5208c56fc99ee4491845ced8a928ec02b7cd9d7ec5f6a'],
    ['merge-log-stream.js', '0f007ab5001b48c61eef89c0021d47e5cf9f8427e6cd222adf708c7e3109390d'],
    ['utils/Splitter.js', '542140b1789c77b6f3a2c982a63865f27ca0984176f6e40a28b4d6959e57a586'],
    ['utils/split-stream.js', '6885c213350e320d9996c9896c9cb7d0211b12d5b607fe7f8bb68f658fef4ce6'],
  ]
  for (const [path, expected] of files) {
    const source = await readFile(
      new URL(`../../packages/logger/dist/${path}`, import.meta.url),
    )
    assert.equal(createHash('sha256').update(source).digest('hex'), expected)
  }
})

/** Verifies separator inclusion, empty records, and chunk-spanning records. */
test('splitter production differential', () => {
  const requests = [
    { operation: 'split', separator: '\n', chunks: [
      bytes('one\n\npart'), bytes('ial\ntail'),
    ] },
    { operation: 'split', separator: '<=>', chunks: [
      bytes('first<='), bytes('>second<=><=>tail'),
    ] },
    { operation: 'split', separator: '\n', chunks: [
      bytes('windows\r\nnext\n'),
    ] },
    { operation: 'split', separator: '🌌', chunks: [
      bytes('a🌌b'), bytes('🌌tail'),
    ] },
  ]
  const goldens = [
    { lines: base64(['one\n', '\n', 'partial\n']) },
    { lines: base64(['first<=>', 'second<=>', '<=>']) },
    { lines: base64(['windows\r\n', 'next\n']) },
    { lines: base64(['a🌌', 'b🌌']) },
  ]
  requests.forEach((request, index) => {
    const oracle = oracleSplit(request)
    assertParity(`splitter golden ${index}`, oracle, goldens[index])
    assertParity(`splitter Go ${index}`, runGo(request), oracle)
  })

  assertParity(
    'empty separator Go boundary',
    runGo({ operation: 'split', separator: '', chunks: [] }),
    { error: 'empty separator' },
  )
})

/** Verifies Pino raw-write routing and byte-for-byte forwarding. */
test('raw routing production differential', () => {
  const lines = [
    '{"id":"trace","level":10}\n',
    '{"id":"info","level":30}\n',
    '{"id":"error","level":50}\n',
    '{"id":"fatal","level":60}\n',
    'not-json\n',
    'null\n',
    '{"id":"missing"}\n',
    '{"id":"nil","level":null}\n',
    '{"id":"string","level":"50"}\n',
    '"primitive"\n',
  ]
  const request = {
    operation: 'route',
    destinations: destinationLevels,
    chunks: lines.map(bytes),
  }
  const oracle = oracleRoute(request)
  assertParity('raw routing golden', oracle, {
    streams: [
      { level: 10, writes: base64([
        lines[0], lines[1], lines[2], lines[3], lines[4], lines[5], lines[8],
      ]) },
      { level: 30, writes: base64([
        lines[1], lines[2], lines[3], lines[4], lines[5], lines[8],
      ]) },
      { level: 50, writes: base64([lines[2], lines[3], lines[8]]) },
      { level: 60, writes: base64([lines[3]]) },
    ],
  })
  assertParity('raw routing Go', runGo(request), oracle)
})

/** Verifies UTF-8 decoding, arbitrary chunks, CRLF, and EOF-tail discard. */
test('merge transport production differential', async () => {
  const prefix = bytes('{"id":"utf8","level":30,"text":"')
  const suffix = bytes('"}\r\nnot-json\n')
  const rest = bytes(
    '{"id":"missing"}\n' +
    '{"id":"nil","level":null}\n' +
    'null\n' +
    '{"id":"string","level":"50"}\n' +
    'unterminated',
  )
  const request = {
    operation: 'merge',
    destinations: destinationLevels,
    chunks: [
      prefix,
      [0xe2],
      [0x82],
      [0xac, ...suffix.slice(0, 4)],
      suffix.slice(4),
      [0xe2, 0x82],
      [0x41, 0x0a, 0xed],
      [0xa0, 0x80, 0x0a, ...rest],
    ],
  }
  const oracle = await oracleMerge(request)
  const utf8 = '{"id":"utf8","level":30,"text":"€"}\r\n'
  const replacementPrefix = '�A\n'
  const replacements = '���\n'
  const invalid = 'not-json\n'
  const nil = 'null\n'
  const stringLevel = '{"id":"string","level":"50"}\n'
  assertParity('merge transport golden', oracle, {
    streams: [
      { level: 10, writes: base64([
        utf8, invalid, replacementPrefix, replacements, nil, stringLevel,
      ]) },
      { level: 30, writes: base64([
        utf8, invalid, replacementPrefix, replacements, nil, stringLevel,
      ]) },
      { level: 50, writes: base64([stringLevel]) },
      { level: 60, writes: [] },
    ],
  })
  assertParity('merge transport Go', runGo(request), oracle)
})

/** Verifies the shared comparator rejects a transport perturbation. */
test('logging transport parity comparator has teeth', () => {
  assert.throws(
    () => assertParity('perturbed transport', { lines: ['YQo='] },
      { lines: ['Ygo='] }),
    /perturbed transport parity mismatch/,
  )
})
