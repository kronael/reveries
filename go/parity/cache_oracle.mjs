/**
 * Drives the real response cache middleware through express.
 *
 * The result is written to file descriptor 3.
 */
import { writeSync } from 'node:fs'
import http from 'node:http'

import express from '../../packages/server/node_modules/express/index.js'

import { cache } from '../../packages/server/dist/api/database/cache-middleware.js'

const chunks = []
for await (const chunk of process.stdin) chunks.push(chunk)
const request = JSON.parse(Buffer.concat(chunks).toString('utf-8'))

const { middleware, clear } = cache(request.duration)

let handled = 0
let current = { status: 200, body: '' }

const app = express()
app.use((req, _res, next) => {
  req.username = req.headers['x-username'] || undefined
  next()
})
app.use(middleware)
app.use((_req, res) => {
  handled++
  res.status(current.status).send(current.body)
})

const server = http.createServer(app)
await new Promise(resolve => server.listen(0, '127.0.0.1', resolve))
const { port } = server.address()

const call = (url, username) =>
  new Promise((resolve, reject) => {
    const headers = username ? { 'x-username': username } : {}
    const clientRequest = http.request(
      { host: '127.0.0.1', port, path: url, method: 'GET', headers },
      response => {
        const parts = []
        response.on('data', chunk => parts.push(chunk))
        response.on('end', () => resolve(Buffer.concat(parts).toString('utf-8')))
      },
    )
    clientRequest.on('error', reject)
    clientRequest.end()
  })

const bodies = []
for (const attempt of request.requests) {
  if (attempt.clear) {
    clear()
    bodies.push('')
    continue
  }
  current = { status: attempt.status || 200, body: attempt.body }
  bodies.push(await call(attempt.url, attempt.username))
}

await new Promise(resolve => server.close(resolve))
writeSync(3, JSON.stringify({ bodies, handled }))
// The cache holds an expiry timer, which would keep this process alive for
// the whole cache duration.
process.exit(0)
