/**
 * Reads the exported argument tables of every command.
 *
 * A mapping is either a plain configuration path or an object with a path, an
 * optional add type, and an optional transform. The transforms are reported by
 * name because a function cannot cross the wire.
 *
 * The result is written to file descriptor 3.
 */
import { writeSync } from 'node:fs'

import { databaseArgvMapping } from '../../packages/cli/dist/database.js'
import { exportArgvMapping } from '../../packages/cli/dist/export.js'
import { fetchArgvMapping } from '../../packages/cli/dist/fetch.js'
import { pluginArgvMapping } from '../../packages/cli/dist/plugin.js'
import { storageArgvMapping } from '../../packages/cli/dist/storage.js'
import { serverArgvMapping } from '../../packages/cli/dist/server.js'

const tables = {
  database: databaseArgvMapping,
  export: exportArgvMapping,
  fetch: fetchArgvMapping,
  plugin: pluginArgvMapping,
  storage: storageArgvMapping,
  server: serverArgvMapping,
}

/** Names a transform by what it does to a known input. */
const transformName = (arg, mapping) => {
  if (typeof mapping.map != 'function') return undefined
  if (arg == 'user') return 'users'
  if (arg == 'ipWhitelistRule') return 'rules'
  if (mapping.map(true) === false) return 'negate'
  if (Array.isArray(mapping.map(['a,b']))) return 'splitList'
  return 'clamp'
}

const chunks = []
for await (const chunk of process.stdin) chunks.push(chunk)
const request = JSON.parse(Buffer.concat(chunks).toString('utf-8'))

const table = tables[request.command]
if (!table) {
  writeSync(3, JSON.stringify({ mappings: null }))
} else {
  const mappings = Object.entries(table).map(([arg, value]) => {
    if (typeof value == 'string') return { arg, path: value }
    const entry = { arg, path: value.path }
    if (value.type) entry.type = value.type
    const transform = transformName(arg, value)
    if (transform) entry.transform = transform
    return entry
  })
  writeSync(3, JSON.stringify({ mappings }))
}
