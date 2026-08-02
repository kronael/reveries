/**
 * Runs the real configuration mapper and path checks.
 *
 * The result is written to file descriptor 3.
 */
import { writeSync } from 'node:fs'

import {
  mapArgs,
  mapConfig,
  getMissingPaths,
  validatePaths,
} from '../../packages/cli/dist/config/map-args.js'

/** Mirrors the shorthand mapper the defaults use. */
const keyValueToProps = (keyName, valueName) => obj => {
  if (obj && typeof obj == 'object' && Object.entries(obj).length == 1) {
    const [key, value] = Object.entries(obj)[0]
    return { [keyName]: key, [valueName]: value }
  }
  return obj
}

const chunks = []
for await (const chunk of process.stdin) chunks.push(chunk)
const request = JSON.parse(Buffer.concat(chunks).toString('utf-8'))

switch (request.operation) {
  case 'mapArgs': {
    const mapping = {}
    for (const entry of request.argv) {
      mapping[entry.arg] = entry.type ? { path: entry.path, type: entry.type } : entry.path
    }
    writeSync(3, JSON.stringify({ config: mapArgs(request.args, request.config, mapping) }))
    break
  }
  case 'missingPaths':
    writeSync(3, JSON.stringify({ missing: getMissingPaths(request.config, request.paths) }))
    break
  case 'validatePaths': {
    let error = null
    try {
      validatePaths(request.config, request.paths)
    } catch (err) {
      error = err.message
    }
    writeSync(3, JSON.stringify({ error }))
    break
  }
  default: {
    const mappings = {}
    for (const mapping of request.mappings) {
      mappings[mapping.path] = keyValueToProps(mapping.keyName, mapping.valueName)
    }
    writeSync(3, JSON.stringify({ config: mapConfig(request.config, mappings) }))
  }
}
