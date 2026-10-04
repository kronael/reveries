// A reverse proxy that strips a path prefix, as the public proxy in front of
// the gallery does.
//
// Usage: node prefix-proxy.mjs <listen-port> <prefix> <target-url>
//
// Requests under /<prefix>/ are forwarded to the target with the prefix
// removed. Method, headers, body and streamed responses pass through, and a
// Location header is left as the target wrote it, so a redirect that escapes
// the prefix stays visible to the test. Anything outside the prefix is a 404.
import http from 'node:http'

const [listenPort, prefix, target] = process.argv.slice(2)
if (!listenPort || !prefix || !target) {
  console.error('Failed: usage: prefix-proxy.mjs <listen-port> <prefix> <target-url>')
  process.exit(1)
}

const base = `/${prefix.replace(/^\/+|\/+$/g, '')}`
const upstream = new URL(target)

const server = http.createServer((request, response) => {
  if (request.url !== base && !request.url.startsWith(`${base}/`)) {
    response.writeHead(404, { 'content-type': 'text/plain' })
    response.end('outside prefix')
    return
  }

  const forwarded = http.request(
    {
      host: upstream.hostname,
      port: upstream.port,
      path: request.url.slice(base.length) || '/',
      method: request.method,
      headers: request.headers,
    },
    upstreamResponse => {
      response.writeHead(upstreamResponse.statusCode, upstreamResponse.headers)
      upstreamResponse.pipe(response)
    },
  )
  forwarded.on('error', error => {
    response.writeHead(502, { 'content-type': 'text/plain' })
    response.end(`upstream failed: ${error.message}`)
  })
  response.on('close', () => forwarded.destroy())
  request.pipe(forwarded)
})

const stop = () => {
  server.close(() => process.exit(0))
  server.closeAllConnections()
}
process.on('SIGINT', stop)
process.on('SIGTERM', stop)

server.listen(Number(listenPort), '127.0.0.1')
