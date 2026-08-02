/**
 * Runs one cli environment request against the TypeScript oracle.
 *
 * The result is written to file descriptor 3.
 */
import { writeSync } from 'node:fs'

import { resolveEnv, useEnvDefaults } from '../../packages/cli/dist/config/env.js'

async function run(request) {
  switch (request.operation) {
    case 'batch': {
      const results = []
      for (const nested of request.requests) results.push(await run(nested))
      return { results }
    }
    case 'resolveEnv': {
      const [, name] = resolveEnv(request.env, request.key)
      return { name }
    }
    case 'useEnvDefaults': {
      const config = {}
      for (const key of request.keys) config[key] = request.config[key]
      useEnvDefaults(config, request.env)
      return {
        config: request.keys.map(key => ({ key, value: config[key] })),
      }
    }
    default:
      throw new Error(`unknown cli operation ${request.operation}`)
  }
}

const chunks = []
for await (const chunk of process.stdin) chunks.push(chunk)
const result = await run(JSON.parse(Buffer.concat(chunks).toString('utf-8')))
writeSync(3, JSON.stringify(result))
