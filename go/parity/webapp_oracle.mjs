/**
 * Drives the real webapp index route and returns the rendered page and its
 * response headers.
 *
 * The route reads its index file from public/ next to the module, which the
 * webapp build populates. The harness runs a byte copy of the compiled module
 * from a directory it owns inside packages/server/dist, so the copy still
 * resolves its dependencies and the real build output is never touched.
 *
 * The result is written to file descriptor 3.
 */
import { writeSync } from 'node:fs'
import { copyFile, mkdir, mkdtemp, rm, rmdir, writeFile } from 'node:fs/promises'
import http from 'node:http'
import path from 'node:path'
import { fileURLToPath, pathToFileURL } from 'node:url'

import express from '../../packages/server/node_modules/express/index.js'

const PAGE = [
  '<html><head><base href="/">',
  '<script>window.__homeGallery={}</script>',
  '</head><body></body></html>',
].join('')

const serverDist = fileURLToPath(new URL('../../packages/server/dist/', import.meta.url))

async function installFixture() {
  const dir = await mkdtemp(path.join(serverDist, '.parity-webapp-'))
  await copyFile(path.join(serverDist, 'webapp.js'), path.join(dir, 'webapp.js'))
  await mkdir(path.join(dir, 'public'))
  await writeFile(path.join(dir, 'public', 'index.html'), PAGE, 'utf-8')
  return dir
}

async function removeFixture(dir) {
  await rm(path.join(dir, 'public', 'index.html'), { force: true })
  await rmdir(path.join(dir, 'public')).catch(() => {})
  await rm(path.join(dir, 'webapp.js'), { force: true })
  await rmdir(dir).catch(() => {})
}

async function renderCase(testCase, webapp, dir) {
  await writeFile(path.join(dir, 'public', 'index.html'), testCase.page ?? PAGE, 'utf-8')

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

const dir = await installFixture()
try {
  const webapp = await import(pathToFileURL(path.join(dir, 'webapp.js')).href)
  const results = []
  for (const nested of request.requests ?? [request]) {
    results.push(await renderCase(nested, webapp, dir))
  }
  writeSync(3, JSON.stringify(request.requests ? { results } : results[0]))
} finally {
  await removeFixture(dir)
}
