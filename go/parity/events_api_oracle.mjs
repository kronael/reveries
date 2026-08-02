/**
 * Drives the real events route and reports what a pushed event returns.
 *
 * The result is written to file descriptor 3.
 */
import { writeSync } from 'node:fs'
import { mkdtempSync } from 'node:fs'
import { tmpdir } from 'node:os'
import http from 'node:http'
import path from 'node:path'

import express from '../../packages/server/node_modules/express/index.js'

import { eventsApi } from '../../packages/server/dist/api/events/index.js'

const chunks = []
for await (const chunk of process.stdin) chunks.push(chunk)
const request = JSON.parse(Buffer.concat(chunks).toString('utf-8'))

const root = mkdtempSync(path.join(tmpdir(), 'events-parity-'))
const router = express.Router()
await eventsApi({
  config: { events: { file: path.join(root, 'events.json') } },
  eventbus: { on() {}, emit() {} },
  router,
})

const app = express()
app.use(express.json())
app.use(router)
const server = http.createServer(app)
await new Promise(resolve => server.listen(0, '127.0.0.1', resolve))
const { port } = server.address()

const post = event =>
  new Promise((resolve, reject) => {
    const body = JSON.stringify(event)
    const clientRequest = http.request(
      {
        host: '127.0.0.1',
        port,
        path: '/api/events',
        method: 'POST',
        headers: { 'Content-Type': 'application/json', 'Content-Length': Buffer.byteLength(body) },
      },
      response => {
        const parts = []
        response.on('data', chunk => parts.push(chunk))
        response.on('end', () => {
          const text = Buffer.concat(parts).toString('utf-8')
          resolve({
            status: response.statusCode,
            // A created event answers with the status text, which carries no
            // contract; only a rejection body is compared.
            body: response.statusCode == 201 ? '' : text,
          })
        })
      },
    )
    clientRequest.on('error', reject)
    clientRequest.end(body)
  })

if (request.stream) {
  // The stream never ends, so the request is aborted once its headers arrive.
  const headers = await new Promise((resolve, reject) => {
    const clientRequest = http.request(
      { host: '127.0.0.1', port, path: '/api/events/stream', method: 'GET' },
      response => {
        resolve({
          status: response.statusCode,
          contentType: response.headers['content-type'],
          connection: response.headers['connection'],
          cacheControl: response.headers['cache-control'],
          contentEncoding: response.headers['content-encoding'],
        })
        clientRequest.destroy()
      },
    )
    clientRequest.on('error', error => {
      if (error.code != 'ECONNRESET') reject(error)
    })
    clientRequest.end()
  })
  server.closeAllConnections?.()
  await new Promise(resolve => server.close(resolve))
  writeSync(3, JSON.stringify(headers))
  process.exit(0)
}

const results = []
for (const event of request.events) results.push(await post(event))
await new Promise(resolve => server.close(resolve))

writeSync(3, JSON.stringify({ results }))
