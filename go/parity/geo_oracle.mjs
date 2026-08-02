/**
 * Drives the real geo reverse plugin against a local server replaying scripted
 * responses and reports the requests, stored files, and logger output.
 *
 * The result is written to file descriptor 3.
 */
import { writeSync } from 'node:fs'
import http from 'node:http'
import { Readable } from 'node:stream'
import { pipeline } from 'node:stream/promises'

import Logger from '../../packages/logger/dist/node.js'

import geoPlugin from '../../packages/extractor/dist/extract/meta/geo-reverse.js'

const logs = []
Logger.add({
  level: 'trace',
  stream: {
    write(line) {
      const entry = JSON.parse(line)
      logs.push({ level: entry.levelName, msg: entry.msg })
    },
  },
})

const entryName = entry =>
  `${entry.sha1sum.substring(0, 7)}:${entry.indexName}:${entry.filename}`

function createStorage(entries) {
  const files = new Map()
  const writes = []
  for (const entry of entries) files.set(entryName(entry), new Set(entry.files))
  return {
    writes,
    hasFile: (entry, suffix) => files.get(entry.toString()).has(suffix),
    writeFile: async (entry, suffix, data) => {
      writes.push({ entry: entry.toString(), suffix, data })
      files.get(entry.toString()).add(suffix)
    },
  }
}

function createServer(responses, requests) {
  let served = 0
  return http.createServer((request, response) => {
    requests.push({
      url: request.url,
      acceptLanguage: request.headers['accept-language'],
      userAgent: request.headers['user-agent'],
    })
    const scripted = responses[served] ?? { status: 200, body: '{}' }
    served++
    response.writeHead(scripted.status)
    response.end(scripted.body)
  })
}

async function runScenario(request) {
  const storage = createStorage(request.entries)
  const requests = []
  const server = createServer(request.responses ?? [], requests)
  await new Promise(resolve => server.listen(0, '127.0.0.1', resolve))
  const { port } = server.address()

  let extractor
  const manager = {
    createLogger: () => Logger('probe'),
    getConfig: () => ({
      extractor: {
        geoReverse: {
          url: `http://127.0.0.1:${port}`,
          ...(request.addressLanguage ? { addressLanguage: request.addressLanguage } : {}),
        },
      },
    }),
    getContext: () => ({}),
    register: async (_type, value) => {
      extractor = value
    },
  }
  await geoPlugin.initialize(manager)
  const stream = await extractor.create(storage)

  const entries = request.entries.map(source => ({
    ...source,
    meta: { exif: source.gpsPosition ? { GPSPosition: source.gpsPosition } : {} },
    toString() {
      return entryName(source)
    },
  }))

  await pipeline(Readable.from(entries), stream, async source => {
    for await (const _entry of source) {
      // drain
    }
  })
  await new Promise(resolve => server.close(resolve))

  // The listen port is dynamic, so it is normalised out of every message.
  const base = `http://127.0.0.1:${port}`
  // The JSON parse failure interpolates the runtime's own SyntaxError text,
  // which Go cannot reproduce. Only the message prefix is compared.
  const normalise = value =>
    value
      .split(base)
      .join('http://geo.test')
      .replace(/(Could not parse request body of .*): (SyntaxError|Error): .*$/, '$1: <parse error>')
  return {
    requests,
    writes: storage.writes,
    logs: logs.splice(0).map(entry => ({ ...entry, msg: normalise(entry.msg) })),
  }
}

const chunks = []
for await (const chunk of process.stdin) chunks.push(chunk)
const request = JSON.parse(Buffer.concat(chunks).toString('utf-8'))
writeSync(3, JSON.stringify(await runScenario(request)))
