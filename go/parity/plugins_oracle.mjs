/**
 * Runs one plugin manager request against the TypeScript oracle.
 *
 * The request arrives as JSON on stdin. Logger output stays on stdout as pino
 * NDJSON; the result is written to file descriptor 3 so the two never mix.
 */
import { writeSync } from 'node:fs'

import Logger from '../../packages/logger/dist/node.js'

import { SemVer } from '../../packages/plugin/dist/manager/load/semver.js'
import { resolve, resolveValid } from '../../packages/plugin/dist/manager/load/resolve.js'
import { resolvePackageEntry, resolveBrowserEntry } from '../../packages/plugin/dist/manager/load/pkg.js'
import { ExtensionRegistry } from '../../packages/plugin/dist/manager/extensionRegistry.js'
import {
  PluginSchema,
  ExtractorSchema,
  DatabaseSchema,
  QuerySchema,
} from '../../packages/plugin/dist/manager/pluginSchemas.js'

/**
 * The Node logger starts with an empty multistream, so oracle log calls are
 * dropped until a stream is attached. Collect them instead of writing them.
 */
const logs = []
Logger.add({
  level: 'trace',
  stream: {
    write(line) {
      const entry = JSON.parse(line)
      // The module field is not compared: @home-gallery/logger binds a module
      // only for loggers created after the first one, so it depends on import
      // order rather than on the module that logged.
      logs.push({level: entry.levelName, msg: entry.msg})
    },
  },
})

const schemas = {
  plugin: PluginSchema,
  extractor: ExtractorSchema,
  database: DatabaseSchema,
  query: QuerySchema,
}

const wireNumber = value => {
  if (Number.isNaN(value)) return 'NaN'
  if (value === Infinity) return 'Infinity'
  if (value === -Infinity) return '-Infinity'
  if (Object.is(value, -0)) return '-0'
  return value
}

/** Rebuilds function markers the JSON request cannot carry. */
const jsValue = value => {
  if (Array.isArray(value)) return value.map(jsValue)
  if (value && typeof value == 'object') {
    if (value.__fn === true && Object.keys(value).length == 1) return () => {}
    return Object.fromEntries(Object.entries(value).map(([key, nested]) => [key, jsValue(nested)]))
  }
  return value
}

const wirePluginValue = value => {
  if (typeof value == 'function') return '[fn]'
  if (typeof value == 'number') return wireNumber(value)
  if (typeof value == 'undefined') return null
  return value
}

const toContext = plugin => ({
  plugin: {...plugin, initialize: () => {}},
  file: null,
  publicDir: null,
  initialized: false,
})

async function run(request) {
  switch (request.operation) {
    case 'batch': {
      const results = []
      for (const nested of request.requests) {
        const before = logs.length
        const result = await run(nested)
        if (nested.operation == 'resolveValid' || nested.operation == 'registry') {
          result.logs = logs.slice(before)
        }
        results.push(result)
      }
      return {results}
    }
    case 'semver.inspect': {
      const version = new SemVer(request.version)
      return {
        major: wireNumber(version.major),
        minor: wireNumber(version.minor),
        patch: wireNumber(version.patch),
        hasMinor: version.hasMinor,
        hasPatch: version.hasPatch,
      }
    }
    case 'semver.matches':
      return {matches: new SemVer(request.version).matches(new SemVer(request.other))}
    case 'resolve': {
      try {
        return {names: resolve(request.plugins.map(toContext)).map(c => c.plugin.name)}
      } catch (err) {
        return {error: {message: err.message, name: err.name, missingDep: err.missingDep}}
      }
    }
    case 'resolveValid':
      return {names: resolveValid(request.plugins.map(toContext)).map(c => c.plugin.name)}
    case 'pkg.entry': {
      const pkg = jsValue(request.pkg)
      return {
        node: resolvePackageEntry(pkg) ?? null,
        browser: resolveBrowserEntry(pkg) ?? null,
      }
    }
    case 'schema.validate': {
      try {
        await schemas[request.schema].validate(jsValue(request.value))
        return {valid: true, error: null}
      } catch (err) {
        return {valid: false, error: String(err)}
      }
    }
    case 'registry': {
      const bound = Object.fromEntries(request.schemas.map(name => [name, schemas[name]]))
      const registry = new ExtensionRegistry(bound, request.disabled ?? [])
      const errors = []
      for (const step of request.steps) {
        const plugin = {...step.plugin, initialize: () => {}}
        try {
          if (step.kind == 'legacy') {
            const factory = {}
            if (step.factory.extractors) factory.getExtractors = () => step.factory.extractors.map(jsValue)
            if (step.factory.databaseMappers) factory.getDatabaseMappers = () => step.factory.databaseMappers.map(jsValue)
            if (step.factory.queryPlugins) factory.getQueryPlugins = () => step.factory.queryPlugins.map(jsValue)
            await registry.registerLegacyFactory(plugin, factory)
          } else {
            await registry.register(plugin, step.type, jsValue(step.extension))
          }
          errors.push(null)
        } catch (err) {
          errors.push(err.message)
        }
      }
      return {
        errors,
        entries: registry.getExtensions().map(entry => ({
          plugin: entry.plugin.name,
          type: entry.type,
          name: wirePluginValue(entry.extension.name),
          phase: wirePluginValue(entry.extension.phase),
          order: wirePluginValue(entry.extension.order),
        })),
        types: registry.getSupportedExtensionTypes(),
      }
    }
    default:
      throw new Error(`unknown plugins operation ${request.operation}`)
  }
}

const chunks = []
for await (const chunk of process.stdin) chunks.push(chunk)
const request = JSON.parse(Buffer.concat(chunks).toString('utf-8'))
const result = await run(request)
if (request.operation == 'resolveValid' || request.operation == 'registry') {
  result.logs = logs
}
writeSync(3, JSON.stringify(result))
