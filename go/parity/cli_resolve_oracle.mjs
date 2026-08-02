/**
 * Runs the real configuration value resolver.
 *
 * The result is written to file descriptor 3.
 */
import { writeSync } from 'node:fs'

import { resolveAll } from '../../packages/cli/dist/config/resolve.js'

const chunks = []
for await (const chunk of process.stdin) chunks.push(chunk)
const request = JSON.parse(Buffer.concat(chunks).toString('utf-8'))

resolveAll(request.object, request.keys, request.config, request.baseDir, request.env)
writeSync(3, JSON.stringify({ object: request.object }))
