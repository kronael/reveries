import http from 'node:http'

const port = Number(process.argv[2])
if (!Number.isInteger(port) || port < 1) {
  console.error('Failed: usage: local-inference.mjs <port>')
  process.exit(1)
}

const requestTimeout = 5_000
const shutdownTimeout = 5_000
const model = 'siglip'
const version = 'e2e-fixture-v1'
const revision = 'e2e-fixture-rev1'
const created = '2026-01-02T03:04:05.000Z'
const images = new Map([
  ['800x800', ['1170e91d4691b57bf677c0bd35096539a3c94c75', [1, 0, 0, 0]]],
  ['128x128', ['1170e91d4691b57bf677c0bd35096539a3c94c75', [1, 0, 0, 0]]],
  ['800x520', ['62dc463499aa9287c546260646fe645c31bf588f', [0, 1, 0, 0]]],
  ['128x84', ['62dc463499aa9287c546260646fe645c31bf588f', [0, 1, 0, 0]]],
  ['534x800', ['e9a87e39f267f28f9d41af500138068863489924', [0, 0, 1, 0]]],
  ['86x128', ['e9a87e39f267f28f9d41af500138068863489924', [0, 0, 1, 0]]],
  ['800x484', ['13d3f32501097496899d0198483f87ae8dc298b2', [0, 0, 0.5, 0.5]]],
  ['128x78', ['13d3f32501097496899d0198483f87ae8dc298b2', [0, 0, 0.5, 0.5]]],
  ['320x180', ['b4527768d519f7ae01195f6a9b4fa8fc3472168a', [0, 0, 0, 1]]],
  ['128x72', ['b4527768d519f7ae01195f6a9b4fa8fc3472168a', [0, 0, 0, 1]]],
])

const descriptor = {
  name: 'e2e-inference',
  version: '1.0.0',
  apiVersion: '1.0',
  capabilities: [{
    name: 'semantic-embeddings',
    hooks: ['extractor', 'database'],
    entrySuffix: 'semantic-embeddings.json',
    mediaTypes: ['image', 'video'],
    fields: [
      { from: 'model', to: 'plugin.e2eInference.model' },
      { from: 'version', to: 'plugin.e2eInference.version' },
      { from: 'revision', to: 'plugin.e2eInference.revision' },
    ],
  }],
}

const schema = {
  type: 'object',
  required: ['srcSha1sum', 'model', 'version', 'revision', 'created', 'data'],
  properties: {
    srcSha1sum: { type: 'string' },
    model: { type: 'string' },
    version: { type: 'string' },
    revision: { type: 'string' },
    created: { type: 'string' },
    data: { type: 'array', minItems: 4, maxItems: 4, items: { type: 'number' } },
  },
}

const within = (promise, milliseconds, message) => {
  let timer
  const timeout = new Promise((_, reject) => {
    timer = setTimeout(() => reject(new Error(message)), milliseconds)
  })
  return Promise.race([promise, timeout]).finally(() => clearTimeout(timer))
}

const json = (response, status, body) => {
  const data = JSON.stringify(body)
  response.writeHead(status, {
    'content-type': 'application/json',
    'content-length': Buffer.byteLength(data),
  })
  response.end(data)
}

const read = request => within(new Promise((resolve, reject) => {
  const chunks = []
  request.on('data', chunk => chunks.push(chunk))
  request.on('end', () => resolve(Buffer.concat(chunks)))
  request.on('error', reject)
}), requestTimeout, 'request body timed out').catch(error => {
  request.destroy(error)
  throw error
})

const jpegSize = data => {
  for (let offset = 2; offset + 8 < data.length;) {
    if (data[offset] !== 0xff) throw new Error('invalid JPEG marker')
    const marker = data[offset + 1]
    const length = data.readUInt16BE(offset + 2)
    if (marker >= 0xc0 && marker <= 0xc3) {
      return `${data.readUInt16BE(offset + 7)}x${data.readUInt16BE(offset + 5)}`
    }
    offset += 2 + length
  }
  throw new Error('JPEG dimensions are absent')
}

const textVector = text => {
  const normalized = text.toLowerCase()
  if (normalized.includes('dog')) return [1, 0, 0, 0]
  if (normalized.includes('city')) return [0, 1, 0, 0]
  if (normalized.includes('beach')) return [0, 0, 1, 0]
  if (normalized.includes('video')) return [0, 0, 0, 1]
  return [0.5, 0.5, 0.5, 0.5]
}

const handle = async (request, response) => {
  try {
    const url = new URL(request.url, `http://${request.headers.host}`)
    if (request.method === 'GET' && url.pathname === '/health') return json(response, 200, { status: 'ok' })
    if (request.method === 'GET' && url.pathname === '/ready') return json(response, 200, { ready: true })
    if (request.method === 'GET' && url.pathname === '/plugin.json') return json(response, 200, descriptor)
    if (request.method === 'GET' && url.pathname === '/extract.schema.json') return json(response, 200, schema)
    if (request.method === 'POST' && url.pathname === '/text-embed') {
      const body = JSON.parse((await read(request)).toString('utf8'))
      if (body.text === 'broken') {
        return json(response, 503, {
          error: { code: 'fixture_unavailable', message: 'deterministic inference failure' },
        })
      }
      return json(response, 200, { model, version, revision, data: textVector(body.text) })
    }
    if (request.method === 'POST' && url.pathname === '/extract') {
      const identity = images.get(jpegSize(await read(request)))
      if (!identity) return json(response, 422, { error: { message: 'unknown fixture image' } })
      return json(response, 200, {
        srcSha1sum: identity[0], model, version, revision, created, data: identity[1],
      })
    }
    return json(response, 404, { error: { message: 'not found' } })
  } catch (error) {
    if (response.headersSent || response.destroyed) return response.destroy(error)
    return json(response, 400, { error: { message: String(error.message || error) } })
  }
}

let shutdownPromise
const server = http.createServer((request, response) => {
  void handle(request, response).catch(error => void shutdown(1, error))
})

const closeServer = async () => {
  if (!server.listening) return
  const closed = new Promise((resolve, reject) => {
    server.close(error => error ? reject(error) : resolve())
    server.closeAllConnections()
  })
  await within(closed, shutdownTimeout, 'inference server did not stop')
}

const shutdown = (status, error) => {
  if (shutdownPromise) return shutdownPromise
  shutdownPromise = (async () => {
    let failed = status !== 0
    if (error) console.error(`Failed: ${error.message || error}`)
    try {
      await closeServer()
    } catch (closeError) {
      failed = true
      console.error(`Failed: ${closeError.message || closeError}`)
    }
    process.exit(failed ? 1 : 0)
  })()
  return shutdownPromise
}

process.on('SIGINT', () => void shutdown(0))
process.on('SIGTERM', () => void shutdown(0))
process.on('uncaughtException', error => void shutdown(1, error))
process.on('unhandledRejection', error => void shutdown(1, error))

try {
  await within(new Promise((resolve, reject) => {
    server.once('error', reject)
    server.listen(port, '127.0.0.1', resolve)
  }), shutdownTimeout, 'inference server did not start')
  server.removeAllListeners('error')
  server.on('error', error => void shutdown(1, error))
} catch (error) {
  await shutdown(1, error)
}
