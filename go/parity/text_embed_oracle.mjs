/**
 * Posts each case to the real text-embed route: an Express app with the JSON
 * body parser the server mounts, and the compiled text-embed handler. The
 * result is the status and the body, parsed when it is JSON, of each answer.
 *
 * The result is written to file descriptor 3.
 */
import { writeSync } from 'node:fs'

import bodyParser from '../../packages/server/node_modules/body-parser/index.js'
import express from '../../packages/server/node_modules/express/index.js'
import { createTextEmbedHandler } from '../../packages/server/dist/api/text-embed.js'

const chunks = []
for await (const chunk of process.stdin) chunks.push(chunk)
const request = JSON.parse(Buffer.concat(chunks).toString('utf-8'))

const app = express()
app.use(bodyParser.json({ limit: '1mb' }))
app.post('/text-embed', createTextEmbedHandler(request.url, request.timeout))
app.use((error, req, res, next) => {
  res.status(error.status || 500).end()
})

const server = await new Promise(resolve => {
  const listening = app.listen(0, '127.0.0.1', () => resolve(listening))
})
const address = `http://127.0.0.1:${server.address().port}/text-embed`

const results = []
for (const test of request.cases) {
  const headers = test.contentType === null ? {} : { 'content-type': test.contentType }
  const response = await fetch(address, { method: 'POST', headers, body: test.body })
  const text = await response.text()
  let body = text
  try {
    body = JSON.parse(text)
  } catch {
    body = text
  }
  results.push({ status: response.status, body })
}
server.close()
writeSync(3, JSON.stringify({ results }))
