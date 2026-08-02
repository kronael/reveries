/**
 * Reads the declarative contract of the database command by running its
 * builder against a recording stand-in for yargs.
 *
 * The result is written to file descriptor 3.
 */
import { writeSync } from 'node:fs'

import fileIndexCli from '../../packages/cli/dist/file-index/index.js'
import extractCli from '../../packages/cli/dist/extractor.js'
import databaseCli from '../../packages/cli/dist/database.js'
import serverCli from '../../packages/cli/dist/server.js'
import storageCli from '../../packages/cli/dist/storage.js'
import exportCli from '../../packages/cli/dist/export.js'
import fetchCli from '../../packages/cli/dist/fetch.js'
import castCli from '../../packages/cli/dist/cast.js'
import interactiveCli from '../../packages/cli/dist/interactive/index.js'
import runCli from '../../packages/cli/dist/run.js'
import pluginCli from '../../packages/cli/dist/plugin.js'

/** Records the option and command calls a builder makes. */
function recorder(names, describe) {
  const record = { names, describe, options: [], subcommands: [] }
  const api = {
    option(table) {
      for (const [name, option] of Object.entries(table)) {
        const entry = { name, describe: option.describe }
        if (option.alias) entry.alias = option.alias
        if (option.boolean) entry.boolean = true
        if (option.string) entry.string = true
        if (option.array) entry.array = true
        if (typeof option.default != 'undefined') entry.default = option.default
        record.options.push(entry)
      }
      return proxy
    },
    options(table) {
      return api.option(table)
    },
    command(commandNames, commandDescribe, builder) {
      // A command is declared either positionally or as a module object.
      if (commandNames && typeof commandNames == 'object' && !Array.isArray(commandNames)) {
        builder = commandNames.builder
        commandDescribe = commandNames.describe
        commandNames = commandNames.command
      }
      const sub = recorder(
        Array.isArray(commandNames) ? commandNames : [commandNames],
        commandDescribe,
      )
      if (typeof builder == 'function') builder(sub.api)
      record.subcommands.push(sub.record)
      return proxy
    },
  }
  // Any other builder call is chainable and carries no contract here.
  const proxy = new Proxy(api, {
    get(target, property) {
      if (property in target) return target[property]
      return () => proxy
    },
  })
  return { record, api: proxy }
}

const readCommand = module => {
  const { record, api } = recorder(
    Array.isArray(module.command) ? module.command : [module.command],
    module.describe,
  )
  if (typeof module.builder == 'function') module.builder(api)
  return record
}

const all = [
  fileIndexCli, extractCli, databaseCli, serverCli, storageCli, exportCli,
  fetchCli, castCli, interactiveCli, runCli, pluginCli,
].map(readCommand)

writeSync(3, JSON.stringify({
  commands: all,
  command: readCommand(databaseCli),
  argMappings: [
    { arg: 'index', path: 'fileIndex.files' },
    { arg: 'journal', path: 'fileIndex.journal' },
    { arg: 'storage', path: 'storage.dir' },
    { arg: 'database', path: 'database.file' },
    { arg: 'exclude', path: 'database.excludes' },
    { arg: 'excludeFromFile', path: 'database.excludeFromFile' },
  ],
  requiredPaths: ['fileIndex.files', 'storage.dir', 'database.file'],
  supportedTypes: ['image', 'rawImage', 'video'],
}))
