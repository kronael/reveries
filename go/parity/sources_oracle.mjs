/**
 * Drives the real sources route through express and reports the listing and
 * the outcome of a file request.
 *
 * The result is written to file descriptor 3.
 */
import { writeSync } from 'node:fs'
import http from 'node:http'

import express from '../../packages/server/node_modules/express/index.js'

import { sourcesApi } from '../../packages/server/dist/api/sources.js'

async function call(request, method, requestPath, headers = {}) {
  const router = express.Router()
  await sourcesApi({ config: { sources: request.sources }, router })

  const app = express()
  app.use(router)
  const server = http.createServer(app)
  await new Promise(resolve => server.listen(0, '127.0.0.1', resolve))
  const { port } = server.address()

  const response = await new Promise((resolve, reject) => {
    const clientRequest = http.request(
      { host: '127.0.0.1', port, path: requestPath, method, headers },
      res => {
        const chunks = []
        res.on('data', chunk => chunks.push(chunk))
        res.on('end', () =>
          resolve({
            status: res.statusCode,
            body: Buffer.concat(chunks).toString('utf-8'),
            contentRange: res.headers['content-range'] ?? null,
            acceptRanges: res.headers['accept-ranges'] ?? null,
          }),
        )
      },
    )
    clientRequest.on('error', reject)
    clientRequest.end()
  })
  await new Promise(resolve => server.close(resolve))
  return response
}

async function run(request) {
  switch (request.operation) {
    case 'batch': {
      const results = []
      for (const nested of request.requests) results.push(await run(nested))
      return { results }
    }
    case 'listSources': {
      const response = await call(request, 'GET', '/api/sources/')
      return JSON.parse(response.body)
    }
    case 'resolveFile': {
      const response = await call(
        request,
        request.method,
        `/api/sources${request.path}`,
        request.range ? { Range: request.range } : {},
      )
      let message = ''
      try {
        message = JSON.parse(response.body)?.error?.message ?? ''
      } catch {
        message = ''
      }
      const served = response.status == 200 || response.status == 206
      return {
        status: response.status,
        message,
        body: served ? response.body : '',
        contentRange: response.contentRange,
        acceptRanges: response.acceptRanges,
      }
    }
    default:
      throw new Error(`unknown sources operation ${request.operation}`)
  }
}

const chunks = []
for await (const chunk of process.stdin) chunks.push(chunk)
const result = await run(JSON.parse(Buffer.concat(chunks).toString('utf-8')))
writeSync(3, JSON.stringify(result))
