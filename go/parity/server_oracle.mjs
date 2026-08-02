/**
 * Runs one server request against the TypeScript oracle.
 *
 * The request arrives as JSON on stdin and the result is written to file
 * descriptor 3, keeping logger output clear of it.
 */
import { writeSync } from 'node:fs'

import {
  isWhitelistIp,
  rules2WhitelistRules,
  defaultIpWhitelistRules,
} from '../../packages/server/dist/auth/ip.js'

const wireNumber = value => {
  if (Number.isNaN(value)) return 'NaN'
  if (value === Infinity) return 'Infinity'
  if (value === -Infinity) return '-Infinity'
  if (Object.is(value, -0)) return '-0'
  if (value === false) return false
  return value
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
    default:
      throw new Error(`unknown server operation ${request.operation}`)
  }
}

const chunks = []
for await (const chunk of process.stdin) chunks.push(chunk)
const result = await run(JSON.parse(Buffer.concat(chunks).toString('utf-8')))
writeSync(3, JSON.stringify(result))
