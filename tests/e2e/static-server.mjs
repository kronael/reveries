import { createReadStream, statSync } from 'node:fs'
import http from 'node:http'
import path from 'node:path'

const [portText, rootArg, baseArg = ''] = process.argv.slice(2)
const port = Number(portText)
const root = path.resolve(rootArg || '')
const base = baseArg.replace(/^\/+|\/+$/g, '')
if (!Number.isInteger(port) || !rootArg) {
  console.error('Failed: usage: static-server.mjs <port> <root> [base]')
  process.exit(1)
}

const types = new Map([
  ['.css', 'text/css'],
  ['.html', 'text/html'],
  ['.ico', 'image/x-icon'],
  ['.jpeg', 'image/jpeg'],
  ['.jpg', 'image/jpeg'],
  ['.js', 'text/javascript'],
  ['.json', 'application/json'],
  ['.png', 'image/png'],
  ['.svg', 'image/svg+xml'],
  ['.webmanifest', 'application/manifest+json'],
  ['.webp', 'image/webp'],
])

const contained = requestPath => {
  const filename = path.resolve(root, `.${requestPath}`)
  return filename === root || filename.startsWith(`${root}${path.sep}`) ? filename : undefined
}

const existing = filename => {
  try {
    const status = statSync(filename)
    return status.isFile() ? status : undefined
  } catch {
    return undefined
  }
}

const server = http.createServer((request, response) => {
  if (request.method !== 'GET' && request.method !== 'HEAD') {
    response.writeHead(405, { allow: 'GET, HEAD' })
    return response.end()
  }
  const url = new URL(request.url, `http://${request.headers.host}`)
  let filename = contained(decodeURIComponent(url.pathname))
  let status = filename && existing(filename)
  if (!status) {
    filename = contained(`/${base ? `${base}/` : ''}index.html`)
    status = filename && existing(filename)
  }
  if (!status) {
    response.writeHead(404, { 'content-type': 'text/plain' })
    return response.end('not found')
  }
  response.writeHead(200, {
    'content-type': types.get(path.extname(filename)) || 'application/octet-stream',
    'content-length': status.size,
    'cache-control': 'no-store',
  })
  if (request.method === 'HEAD') return response.end()
  createReadStream(filename).pipe(response)
})

const stop = () => {
  server.close(() => process.exit(0))
  server.closeAllConnections()
}
process.on('SIGINT', stop)
process.on('SIGTERM', stop)
server.listen(port, '127.0.0.1')
