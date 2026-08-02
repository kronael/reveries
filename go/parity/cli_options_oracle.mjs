/**
 * Reads the real command line option tables and command names.
 *
 * The result is written to file descriptor 3.
 */
import { writeSync } from 'node:fs'

import { buildOptions } from '../../packages/cli/dist/build.js'
import { loggerOptions } from '../../packages/cli/dist/logger.js'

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

const toEntry = ([name, option]) => {
  const entry = { name, describe: option.describe }
  if (option.alias) entry.alias = option.alias
  if (option.type) entry.type = option.type
  if (option.boolean) entry.boolean = true
  if (option.choices) entry.choices = option.choices
  if (typeof option.default != 'undefined') entry.default = option.default
  return entry
}

const options = [
  ...Object.entries(buildOptions).map(toEntry),
  ...Object.entries(loggerOptions).map(toEntry),
]

const commands = [
  fileIndexCli, extractCli, databaseCli, serverCli, storageCli, exportCli,
  fetchCli, castCli, interactiveCli, runCli, pluginCli,
].map(command => (Array.isArray(command.command) ? command.command : [command.command]))

writeSync(3, JSON.stringify({
  options,
  commands,
  usage: 'Usage: $0 [global options] <command> [options]',
  epilog: '(c) 2024 HomeGallery - https://home-gallery.org',
  env: 'GALLERY',
}))
