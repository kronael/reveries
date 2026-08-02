/**
 * Drives the real api error responder through express and returns the status
 * and body it sends.
 *
 * The result is written to file descriptor 3.
 */
import { writeSync } from 'node:fs'
import http from 'node:http'

import express from '../../packages/server/node_modules/express/index.js'

import { sendError } from '../../packages/server/dist/api/error/index.js'

async function send(code, message) {
  const app = express()
  app.use((_req, res) => sendError(res, code, message))

  const server = http.createServer(app)
  await new Promise(resolve => server.listen(0, '127.0.0.1', resolve))
  const { port } = server.address()

  const response = await new Promise((resolve, reject) => {
    const request = http.request({ host: '127.0.0.1', port, path: '/', method: 'GET' }, res => {
      const chunks = []
      res.on('data', chunk => chunks.push(chunk))
      res.on('end', () =>
        resolve({ status: res.statusCode, body: Buffer.concat(chunks).toString('utf-8') }),
      )
    })
    request.on('error', reject)
    request.end()
  })
  await new Promise(resolve => server.close(resolve))
  return response
}

async function run(request) {
  if (request.operation == 'batch') {
    const results = []
    for (const nested of request.requests) results.push(await run(nested))
    return { results }
  }
  return send(request.code, request.message)
}

const chunks = []
for await (const chunk of process.stdin) chunks.push(chunk)
const result = await run(JSON.parse(Buffer.concat(chunks).toString('utf-8')))
writeSync(3, JSON.stringify(result))
