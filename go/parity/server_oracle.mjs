/**
 * Runs one server request against the TypeScript oracle.
 *
 * The request arrives as JSON on stdin and the result is written to file
 * descriptor 3, keeping logger output clear of it.
 */
import { writeSync } from 'node:fs'
import http from 'node:http'

import express from '../../packages/server/node_modules/express/index.js'
import {
  isWhitelistIp,
  rules2WhitelistRules,
  defaultIpWhitelistRules,
} from '../../packages/server/dist/auth/ip.js'
import {
  augmentReqByUserMiddleware,
  createBasicAuthMiddleware,
} from '../../packages/server/dist/auth/index.js'
import { matchesUser, users2UserMap } from '../../packages/server/dist/auth/user.js'

const wireNumber = value => {
  if (Number.isNaN(value)) return 'NaN'
  if (value === Infinity) return 'Infinity'
  if (value === -Infinity) return '-Infinity'
  if (Object.is(value, -0)) return '-0'
  if (value === false) return false
  return value
}

/**
 * Serves one request through the app the gallery builds around its auth
 * middleware and returns what the client receives. Headers may be arrays,
 * which are sent as repeated lines.
 */
async function serveRequest(configure, headers) {
  const app = express()
  app.enable('trust proxy')
  configure(app)
  const server = http.createServer(app)
  await new Promise(resolve => server.listen(0, '127.0.0.1', resolve))
  const { port } = server.address()

  const response = await new Promise((resolve, reject) => {
    const request = http.request(
      { host: '127.0.0.1', port, path: '/', method: 'GET', headers },
      res => {
        const chunks = []
        res.on('data', chunk => chunks.push(chunk))
        res.on('end', () => resolve({ res, body: Buffer.concat(chunks).toString('utf-8') }))
      },
    )
    request.on('error', reject)
    request.end()
  })
  await new Promise(resolve => server.close(resolve))
  return response
}

async function authRequest({ users, rules, headers }) {
  const { res, body } = await serveRequest(app => {
    app.use(augmentReqByUserMiddleware())
    if (users.length) {
      app.use(createBasicAuthMiddleware(users, rules ?? defaultIpWhitelistRules))
    }
    app.use((req, response) =>
      response.json({ username: req.username ?? null, ignoreAuth: req.ignoreAuth ?? null }),
    )
  }, headers ?? {})

  const contentType = res.headers['content-type']
  return {
    status: res.statusCode,
    contentType,
    wwwAuthenticate: res.headers['www-authenticate'] ?? null,
    body: contentType?.startsWith('application/json') ? JSON.parse(body) : body,
  }
}

async function clientIp({ forwardedFor }) {
  const headers = forwardedFor === undefined ? {} : { 'x-forwarded-for': forwardedFor }
  const { body } = await serveRequest(app => app.use((req, res) => res.send(req.ip)), headers)
  return { ip: body }
}

function userMatches({ users, username, password }) {
  try {
    return { matches: matchesUser(users2UserMap(users), username, password) }
  } catch {
    return { throws: true }
  }
}

async function run(request) {
  switch (request.operation) {
    case 'batch': {
      const results = []
      for (const nested of request.requests) results.push(await run(nested))
      return { results }
    }
    case 'compileRules':
      return {
        rules: rules2WhitelistRules(request.rules).map(rule => ({
          type: rule.type,
          value: rule.value,
          networkPrefix: wireNumber(rule.networkPrefix),
          networkMask: wireNumber(rule.networkMask),
        })),
      }
    case 'isWhitelistIp':
      return {
        allowed: isWhitelistIp(rules2WhitelistRules(request.rules), request.ip),
      }
    case 'defaultRules':
      return { rules: defaultIpWhitelistRules.map(rule => `${rule.type}:${rule.value}`) }
    case 'matchesUser':
      return userMatches(request)
    case 'authRequest':
      return authRequest(request)
    case 'clientIp':
      return clientIp(request)
    default:
      throw new Error(`unknown server operation ${request.operation}`)
  }
}

const chunks = []
for await (const chunk of process.stdin) chunks.push(chunk)
const result = await run(JSON.parse(Buffer.concat(chunks).toString('utf-8')))
writeSync(3, JSON.stringify(result))
