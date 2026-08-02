/**
 * Drives the real database route over http.
 *
 * The query executor is stubbed so the route's own behaviour is what is
 * compared: the not loaded response, whether a page was asked for, and the
 * body it builds.
 *
 * The result is written to file descriptor 3.
 */
import { writeSync } from 'node:fs'
import { mkdtempSync } from 'node:fs'
import { tmpdir } from 'node:os'
import http from 'node:http'
import path from 'node:path'

import express from '../../packages/server/node_modules/express/index.js'

import { databaseApi } from '../../packages/server/dist/api/database/index.js'

const chunks = []
for await (const chunk of process.stdin) chunks.push(chunk)
const request = JSON.parse(Buffer.concat(chunks).toString('utf-8'))

const root = mkdtempSync(path.join(tmpdir(), 'dbroute-'))
const databaseFile = path.join(root, 'database.db')

// The route reads its database from disk, so a real one is written when the
// case wants it loaded.
if (request.loaded) {
  const { writeDatabase } = await import('../../packages/database/dist/index.js')
  await new Promise((resolve, reject) =>
    writeDatabase(databaseFile, request.entries ?? [], err => (err ? reject(err) : resolve())),
  )
}

const router = express.Router()

const context = {
  config: { database: { file: databaseFile } },
  eventbus: { on() {}, emit() {} },
  router,
  events: { read: cb => cb(null, { data: [] }) },
  executeQuery: async entries => entries,
}
await databaseApi(context)

const app = express()
app.use(router)
const server = http.createServer(app)
await new Promise(resolve => server.listen(0, '127.0.0.1', resolve))
const { port } = server.address()

const query = []
if (typeof request.offset != 'undefined' && request.offset !== null) {
  query.push(`offset=${encodeURIComponent(request.offset)}`)
}
if (typeof request.limit != 'undefined' && request.limit !== null) {
  query.push(`limit=${encodeURIComponent(request.limit)}`)
}
const suffix = query.length ? `?${query.join('&')}` : ''

const call = () => new Promise((resolve, reject) => {
  const clientRequest = http.request(
    { host: '127.0.0.1', port, path: `/api/database.json${suffix}`, method: 'GET' },
    res => {
      const parts = []
      res.on('data', chunk => parts.push(chunk))
      res.on('end', () =>
        resolve({ status: res.statusCode, body: Buffer.concat(parts).toString('utf-8') }),
      )
    },
  )
  clientRequest.on('error', reject)
  clientRequest.end()
})

// The route reads its database asynchronously, so the first requests may
// arrive before it is loaded.
let response = await call()
for (let attempt = 0; request.loaded && response.status == 404 && attempt < 50; attempt++) {
  await new Promise(resolve => setTimeout(resolve, 40))
  response = await call()
}
await new Promise(resolve => server.close(resolve))

if (request.firstEntries) {
  // The context exposes the first entries the share pages render.
  const first = await context.database.getFirstEntries(request.count, {
    username: request.username,
  })
  writeSync(3, JSON.stringify({ entries: first.map(entry => JSON.stringify(entry)) }))
  process.exit(0)
}

writeSync(3, JSON.stringify(response))
process.exit(0)
