/**
 * Runs the real command defaults.
 *
 * The database defaults carry a build stamp taken at import time, which the
 * caller replaces so the two sides describe the same build.
 *
 * The result is written to file descriptor 3.
 */
import { writeSync } from 'node:fs'

import { setDatabaseDefaults } from '../../packages/cli/dist/database.js'
import { setStorageDefaults } from '../../packages/cli/dist/storage.js'

const chunks = []
for await (const chunk of process.stdin) chunks.push(chunk)
const request = JSON.parse(Buffer.concat(chunks).toString('utf-8'))

const config = request.config ?? {}
if (request.command == 'database') {
  setDatabaseDefaults(config, request.basePluginFiles ?? [])
  config.database.updated = request.updated
} else {
  setStorageDefaults(config)
}

writeSync(3, JSON.stringify({ config }))
