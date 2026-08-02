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
import {
  setExtractorDefaults,
  migrateExtractorConfig,
} from '../../packages/cli/dist/extractor.js'
import { setServerDefaults } from '../../packages/cli/dist/server.js'
import { setExportMetaDefaults } from '../../packages/cli/dist/export.js'
import { setFetchDefaults } from '../../packages/cli/dist/fetch.js'
import { setCreatePluginDefaults } from '../../packages/cli/dist/plugin.js'

const chunks = []
for await (const chunk of process.stdin) chunks.push(chunk)
const request = JSON.parse(Buffer.concat(chunks).toString('utf-8'))

const apply = (command, config, pluginFiles, updated) => {
  switch (command) {
    case 'database':
      setDatabaseDefaults(config, pluginFiles)
      config.database.updated = updated
      return
    case 'storage':
      return setStorageDefaults(config)
    case 'extractor':
      setExtractorDefaults(config, pluginFiles)
      return migrateExtractorConfig(config)
    case 'server':
      return setServerDefaults(config, pluginFiles)
    case 'export':
      return setExportMetaDefaults(config)
    case 'fetch':
      return setFetchDefaults(config)
    case 'plugin':
      return setCreatePluginDefaults(config)
    default:
      throw new Error(`unknown command ${command}`)
  }
}

if (request.cases) {
  const results = request.cases.map(({ command, config, pluginFiles, updated }) => {
    const target = config ?? {}
    try {
      apply(command, target, pluginFiles ?? [], updated)
      return { config: target }
    } catch (err) {
      return { error: String(err?.message ?? err) }
    }
  })
  writeSync(3, JSON.stringify({ results }))
} else {
  const config = request.config ?? {}
  apply(request.command, config, request.basePluginFiles ?? [], request.updated)
  writeSync(3, JSON.stringify({ config }))
}
