/**
 * Runs the real argument mapper over the real command tables, so the argument
 * transformations are exercised as the commands use them.
 *
 * The result is written to file descriptor 3.
 */
import { writeSync } from 'node:fs'

import { mapArgs } from '../../packages/cli/dist/config/map-args.js'
import { serverArgvMapping } from '../../packages/cli/dist/server.js'
import { exportArgvMapping } from '../../packages/cli/dist/export.js'
import { extractorArgvMapping } from '../../packages/cli/dist/extractor.js'
import { databaseArgvMapping } from '../../packages/cli/dist/database.js'
import { storageArgvMapping } from '../../packages/cli/dist/storage.js'

const tables = {
  server: serverArgvMapping,
  export: exportArgvMapping,
  extractor: extractorArgvMapping,
  database: databaseArgvMapping,
  storage: storageArgvMapping,
}

const chunks = []
for await (const chunk of process.stdin) chunks.push(chunk)
const request = JSON.parse(Buffer.concat(chunks).toString('utf-8'))

const results = request.cases.map(({ command, args, config }) => {
  const table = tables[command]
  if (!table) {
    return { error: `unknown command ${command}` }
  }
  return { config: mapArgs(args, config ?? {}, table) }
})

writeSync(3, JSON.stringify({ results }))
process.exit(0)
