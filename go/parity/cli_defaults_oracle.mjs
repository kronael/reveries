/**
 * Runs the real configuration defaults expansion.
 *
 * The result is written to file descriptor 3.
 */
import { writeSync } from 'node:fs'

import { expandConfigDefaults } from '../../packages/cli/dist/config/expand-defaults.js'

const chunks = []
for await (const chunk of process.stdin) chunks.push(chunk)
const request = JSON.parse(Buffer.concat(chunks).toString('utf-8'))

writeSync(3, JSON.stringify({ config: expandConfigDefaults(request.config ?? {}, request.env) }))
