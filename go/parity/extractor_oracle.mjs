/**
 * Runs one extraction request against the TypeScript oracle.
 *
 * The request arrives as JSON on stdin and the result is written to file
 * descriptor 3, keeping logger output clear of it.
 */
import { writeSync } from 'node:fs'
import http from 'node:http'
import { Readable } from 'node:stream'
import { pipeline } from 'node:stream/promises'

import Logger from '../../packages/logger/dist/node.js'

import {
  apiServerEntry,
  validateSiglipEmbedding,
} from '../../packages/extractor/dist/extract/image/api-server.js'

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

/** Mirrors the toString of a storage entry used in log messages. */
const entryName = entry =>
  `${entry.sha1sum.substring(0, 7)}:${entry.indexName}:${entry.filename}`

const toEntry = source => ({
  ...source,
  toString() {
    return entryName(source)
  },
})

function createStorage(entries) {
  const files = new Map()
  const previews = new Map()
  const writes = []
  for (const entry of entries) {
    files.set(entryName(entry), new Set(entry.files))
    previews.set(entryName(entry), entry.preview)
  }

  return {
    writes,
    hasFile: (entry, suffix) => files.get(entry.toString()).has(suffix),
    readFile: async (entry, _suffix) =>
      Buffer.from(previews.get(entry.toString()), 'utf-8'),
    writeFile: async (entry, suffix, data) => {
      writes.push({ entry: entry.toString(), suffix, data })
      files.get(entry.toString()).add(suffix)
    },
  }
}

/** Replays the scripted responses in order and records what was requested. */
function createServer(responses, requests) {
  let served = 0
  const server = http.createServer((request, response) => {
    const chunks = []
    request.on('data', chunk => chunks.push(chunk))
    request.on('end', () => {
      requests.push({
        path: request.url,
        method: request.method,
        contentType: request.headers['content-type'],
        body: Buffer.concat(chunks).toString('utf-8'),
      })
      const scripted = responses[served] ?? { status: 200, body: '{}' }
      served++
      response.writeHead(scripted.status)
      response.end(scripted.body)
    })
  })
  return server
}

async function runScenario(request) {
  const storage = createStorage(request.entries)
  const requests = []
  const server = createServer(request.responses ?? [], requests)
  await new Promise(resolve => server.listen(0, '127.0.0.1', resolve))
  const { port } = server.address()

  const stream = apiServerEntry(storage, {
    name: request.options.name,
    apiServerUrl: `http://127.0.0.1:${port}`,
    apiPath: request.options.apiPath,
    imagePreviewSuffixes: request.options.imagePreviewSuffixes,
    entrySuffix: request.options.entrySuffix,
    concurrent: 1,
    timeout: request.options.timeout,
    validateResponse:
      request.options.validate == 'siglip' ? validateSiglipEmbedding : undefined,
  })

  const entries = request.entries.map(toEntry)
  await pipeline(Readable.from(entries), stream, async source => {
    // Drain the stream so every entry is processed.
    for await (const _entry of source) {
      // discard
    }
  })
  await new Promise(resolve => server.close(resolve))

  return { requests, writes: storage.writes, logs: logs.splice(0) }
}

async function run(request) {
  switch (request.operation) {
    case 'batch': {
      const results = []
      for (const nested of request.requests) results.push(await run(nested))
      return { results }
    }
    case 'validateSiglip': {
      try {
        validateSiglipEmbedding(request.data)
        return { valid: true, error: null }
      } catch (err) {
        return { valid: false, error: String(err) }
      }
    }
    case 'apiEntry':
      return runScenario(request)
    default:
      throw new Error(`unknown extractor operation ${request.operation}`)
  }
}

const chunks = []
for await (const chunk of process.stdin) chunks.push(chunk)
const result = await run(JSON.parse(Buffer.concat(chunks).toString('utf-8')))
writeSync(3, JSON.stringify(result))
