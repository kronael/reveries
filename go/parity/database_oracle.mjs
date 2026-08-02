/**
 * Runs one database request against the TypeScript oracle.
 *
 * The request arrives as JSON on stdin and the result is written to file
 * descriptor 3, keeping logger output clear of it.
 */
import { writeSync } from 'node:fs'

import Logger from '../../packages/logger/dist/node.js'
import { SemVer, serialize } from '../../packages/common/dist/index.js'

import {
  getDatabaseFileType,
  getMigrationsFor,
  migrate,
} from '../../packages/database/dist/database/migrate.js'

const logs = []
Logger.add({
  level: 'trace',
  stream: {
    write(line) {
      const entry = JSON.parse(line)
      logs.push({ level: entry.levelName, msg: entry.msg })
    },
  },
})

/** Rebuilds a value from the wire encoding, keeping property order. */
const fromWire = value => {
  switch (value.kind) {
    case 'null':
      return null
    case 'undefined':
      return undefined
    case 'number':
      return value.value
    case 'string':
      return value.value
    case 'bool':
      return value.value
    case 'stringUnits':
      return String.fromCharCode(...value.units)
    case 'array':
      return value.values.map(fromWire)
    case 'object': {
      const result = {}
      for (const entry of value.entries) {
        result[entry.name] = fromWire(entry.value)
      }
      return result
    }
    default:
      throw new Error(`unknown wire kind ${value.kind}`)
  }
}

async function run(request) {
  switch (request.operation) {
    case 'batch': {
      const results = []
      for (const nested of request.requests) results.push(await run(nested))
      return { results }
    }
    case 'fileType':
      return { type: getDatabaseFileType().toString() }
    case 'migrationsFor':
      return {
        versions: getMigrationsFor(new SemVer(request.baseVersion)).map(m => m.version),
      }
    case 'migrate': {
      const database = {
        type: request.type,
        data: request.data.map(fromWire),
      }
      try {
        await migrate(database)
      } catch (err) {
        return { error: err.message }
      }
      return {
        type: database.type,
        entries: database.data.map(entry => serialize(entry)),
        logs: logs.splice(0),
        error: null,
      }
    }
    default:
      throw new Error(`unknown database operation ${request.operation}`)
  }
}

const chunks = []
for await (const chunk of process.stdin) chunks.push(chunk)
const result = await run(JSON.parse(Buffer.concat(chunks).toString('utf-8')))
writeSync(3, JSON.stringify(result))
