/**
 * Runs the real query context builder over fabricated requests.
 *
 * The result is written to file descriptor 3.
 */
import { writeSync } from 'node:fs'

import { createQueryContext } from '../../packages/server/dist/api/database/queryContext.js'

const chunks = []
for await (const chunk of process.stdin) chunks.push(chunk)
const request = JSON.parse(Buffer.concat(chunks).toString('utf-8'))

const requests = request.requests.map(entry => {
  const req = {}
  if (entry.method) req.method = entry.method
  req.headers = entry.forwardedFor ? { 'x-forwarded-for': entry.forwardedFor } : {}
  if (entry.remoteAddress) req.socket = { remoteAddress: entry.remoteAddress }
  if (typeof entry.ignoreAuth != 'undefined') req.ignoreAuth = entry.ignoreAuth
  if (entry.username) req.username = entry.username

  const context = createQueryContext({ config: {} }, req)
  const plugin = context.plugin.req
  if (plugin === false) return false
  return {
    remoteAddress: plugin.remoteAddress ?? '',
    ignoreAuth: plugin.ignoreAuth ?? null,
    username: plugin.username,
  }
})

writeSync(3, JSON.stringify({ requests }))
