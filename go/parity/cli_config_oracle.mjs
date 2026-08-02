/**
 * Runs the real configuration resolver over a whole configuration.
 *
 * The result is written to file descriptor 3.
 */
import { writeSync } from 'node:fs'

import { resolveConfig } from '../../packages/cli/dist/config/resolve-config.js'

const chunks = []
for await (const chunk of process.stdin) chunks.push(chunk)
const request = JSON.parse(Buffer.concat(chunks).toString('utf-8'))

writeSync(3, JSON.stringify({ config: resolveConfig(request.config, request.baseDir, request.env) }))
