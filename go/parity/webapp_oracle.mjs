/**
 * Drives the real webapp index route and returns the rendered page and its
 * response headers.
 *
 * The route reads its index file from dist/public, which the webapp build
 * populates and which is absent in a server only build. The harness installs a
 * fixture there and removes it again, so it never overwrites build output.
 *
 * The result is written to file descriptor 3.
 */
import { writeSync } from 'node:fs'
import { mkdir, rm, rmdir, writeFile, access } from 'node:fs/promises'
import http from 'node:http'
import path from 'node:path'
import { fileURLToPath } from 'node:url'

import express from '../../packages/server/node_modules/express/index.js'

const PAGE = [
  '<html><head><base href="/">',
  '<script>window.__homeGallery={}</script>',
  '</head><body></body></html>',
].join('')

const publicDir = fileURLToPath(new URL('../../packages/server/dist/public/', import.meta.url))
const indexFile = path.join(publicDir, 'index.html')

const exists = async file => access(file).then(() => true, () => false)

async function installFixture() {
  if (await exists(indexFile)) {
    throw new Error(`refusing to overwrite existing ${indexFile}`)
  }
  await mkdir(publicDir, { recursive: true })
  await writeFile(indexFile, PAGE, 'utf-8')
}

async function removeFixture() {
  await rm(indexFile, { force: true })
  await rmdir(publicDir).catch(() => {})
}

async function renderCase(testCase, webapp) {
  const router = express.Router()
  router.use((req, _res, next) => {
    req.webapp = {
      basePath: testCase.basePath,
      injectRemoteConsole: testCase.injectRemoteConsole,
      state: testCase.state,
    }
    next()
  })
  await webapp.webapp({ router })

  const app = express()
  app.use(router)
  const server = http.createServer(app)
  await new Promise(resolve => server.listen(0, '127.0.0.1', resolve))
  const { port } = server.address()

  const response = await new Promise((resolve, reject) => {
    const request = http.request(
      { host: '127.0.0.1', port, path: '/', method: 'GET' },
      res => {
        const chunks = []
        res.on('data', chunk => chunks.push(chunk))
        res.on('end', () =>
          resolve({
            body: Buffer.concat(chunks).toString('utf-8'),
            contentType: res.headers['content-type'],
            cacheControl: res.headers['cache-control'],
          }),
        )
      },
    )
    request.on('error', reject)
    request.end()
  })
  await new Promise(resolve => server.close(resolve))
  return response
}

const chunks = []
for await (const chunk of process.stdin) chunks.push(chunk)
const request = JSON.parse(Buffer.concat(chunks).toString('utf-8'))

await installFixture()
try {
  const webapp = await import('../../packages/server/dist/webapp.js')
  const results = []
  for (const nested of request.requests ?? [request]) {
    results.push(await renderCase(nested, webapp))
  }
  writeSync(3, JSON.stringify(request.requests ? { results } : results[0]))
} finally {
  await removeFixture()
}
