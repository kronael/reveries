/**
 * Drives the real social meta tag middleware through express and returns the
 * injected head block.
 *
 * The result is written to file descriptor 3, keeping logger output clear.
 */
import { writeSync } from 'node:fs'
import http from 'node:http'

import express from '../../packages/server/node_modules/express/index.js'

import { socialMetaTagsMiddleware } from '../../packages/server/dist/social-meta-tags-middleware.js'

const PAGE = '<html><head><title>x</title></head><body></body></html>'

async function renderCase(testCase) {
  const router = express.Router()
  const context = {
    config: testCase.config,
    router,
    database: {
      filterDatabase: async () => ({ data: testCase.entry ? [testCase.entry] : [] }),
    },
  }
  await socialMetaTagsMiddleware(context)

  const app = express()
  app.use(router)
  app.use((req, res) => res.send(PAGE))

  const server = http.createServer(app)
  await new Promise(resolve => server.listen(0, '127.0.0.1', resolve))
  const { port } = server.address()

  const body = await new Promise((resolve, reject) => {
    const request = http.request(
      { host: '127.0.0.1', port, path: testCase.path, method: 'GET', headers: testCase.headers },
      response => {
        const chunks = []
        response.on('data', chunk => chunks.push(chunk))
        response.on('end', () => resolve(Buffer.concat(chunks).toString('utf-8')))
      },
    )
    request.on('error', reject)
    request.end()
  })
  await new Promise(resolve => server.close(resolve))

  const head = body.slice(body.indexOf('<head>') + 6, body.indexOf('</head>'))
  return { head, injected: body != PAGE }
}

async function run(request) {
  switch (request.operation) {
    case 'batch': {
      const results = []
      for (const nested of request.requests) results.push(await run(nested))
      return { results }
    }
    case 'socialMetaTags':
      return renderCase(request)
    default:
      throw new Error(`unknown social operation ${request.operation}`)
  }
}

const chunks = []
for await (const chunk of process.stdin) chunks.push(chunk)
const result = await run(JSON.parse(Buffer.concat(chunks).toString('utf-8')))
writeSync(3, JSON.stringify(result))
