import assert from 'node:assert/strict'
import { createHash } from 'node:crypto'
import { readFile } from 'node:fs/promises'
import { spawnSync } from 'node:child_process'
import { Readable } from 'node:stream'
import { pipeline } from 'node:stream/promises'
import test from 'node:test'

import { parseJson } from '../../packages/stream/dist/index.js'

import { assertParity } from './compare.mjs'

const parityBinary = process.env.PARITY_BIN

const bytes = value => ({ kind: 'bytes', data: [...Buffer.from(value)] })
const rawBytes = data => ({ kind: 'bytes', data })

function float64Hex(value) {
  const buffer = new ArrayBuffer(8)
  new DataView(buffer).setFloat64(0, value)
  return new DataView(buffer).getBigUint64(0).toString(16).padStart(16, '0')
}

function snapshot(value) {
  if (value === null) return { kind: 'null' }
  if (typeof value === 'boolean') return { kind: 'bool', value }
  if (typeof value === 'number') return { kind: 'number', bits: float64Hex(value) }
  if (typeof value === 'string') return { kind: 'string', value }
  if (Array.isArray(value)) return { kind: 'array', values: value.map(snapshot) }
  return {
    kind: 'object',
    entries: Object.entries(value).map(([name, nested]) => ({
      name,
      value: snapshot(nested),
    })),
  }
}

function runGo(request) {
  const result = spawnSync(parityBinary, ['stream.json'], {
    encoding: 'utf8',
    input: JSON.stringify(request),
  })
  assert.equal(result.status, 0, result.stderr)
  return JSON.parse(result.stdout)
}

async function oracle(request) {
  const chunks = request.chunks.map(chunk => {
    if (chunk.kind === 'bytes') return Buffer.from(chunk.data)
    return 42
  })
  const output = []
  const transform = parseJson()
  transform.on('data', value => output.push(snapshot(value)))
  const result = { output }
  try {
    await pipeline(Readable.from(chunks), transform)
  } catch (error) {
    result.error = error.name
    const detail = /^Could not parse JSON: (SyntaxError|TypeError)(?: \[[^\]]+\])?:/
      .exec(error.message)
    assert.ok(detail, `unexpected parseJson error: ${error.message}`)
    result.detail = `Could not parse JSON: ${detail[1]}`
  }
  return result
}

test('stream JSON production oracle is pinned', async () => {
  assert.equal(process.versions.node, '22.23.2')
  const source = await readFile(
    new URL('../../packages/stream/dist/parse-json.js', import.meta.url),
  )
  assert.equal(createHash('sha256').update(source).digest('hex'),
    '11b6aced90bcf9fc3f53f72b0e0ec0d78d6a28dc5c237aad552c9c3e2242f9a6')
})

test('stream JSON chunking and object order production differential', async () => {
  const encoded = Buffer.from('{"text":"café","items":[true,2]}')
  const requests = [
    { chunks: [bytes('{"10":"ten","2":"two","b":1,'),
      bytes('"a":2,"b":3,"01":"leading","__proto__":4}')] },
    { chunks: [rawBytes([...encoded.subarray(0, 13)]),
      rawBytes([...encoded.subarray(13, 14)]),
      rawBytes([...encoded.subarray(14)])] },
  ]
  for (const request of requests) {
    assertParity('stream JSON Go', runGo(request), await oracle(request))
  }
})

test('stream JSON UTF-8 and primitive production differential', async () => {
  const requests = [
    { chunks: [rawBytes([0x22, 0x80, 0x80, 0x22])] },
    { chunks: [rawBytes([0x22, 0xe2]), rawBytes([0x82, 0x22])] },
    { chunks: [bytes('true')] },
    { chunks: [bytes('"text"')] },
    { chunks: [bytes('-0')] },
    { chunks: [bytes('1e400')] },
    { chunks: [bytes('[false,3,"x"]')] },
    { chunks: [bytes('null')] },
  ]
  for (const request of requests) {
    assertParity('stream JSON primitive Go', runGo(request), await oracle(request))
  }
})

test('stream JSON errors stay loud production differential', async () => {
  const requests = [
    { chunks: [] },
    { chunks: [bytes('{')] },
    { chunks: [rawBytes([0xff])] },
    { chunks: [{ kind: 'number' }] },
  ]
  for (const request of requests) {
    const expected = await oracle(request)
    assert.equal(expected.error, 'Error')
    assertParity('stream JSON error Go', runGo(request), expected)
  }
})

test('stream JSON comparator has teeth', () => {
  assert.throws(
    () => assertParity('perturbed stream JSON',
      { output: [{ kind: 'bool', value: false }] },
      { output: [{ kind: 'bool', value: true }] }),
    /perturbed stream JSON parity mismatch/,
  )
})
