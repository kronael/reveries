/**
 * Runs the real configuration validation.
 *
 * The result is written to file descriptor 3.
 */
import { writeSync } from 'node:fs'

import Logger from '../../packages/logger/dist/node.js'

import { validateConfig } from '../../packages/cli/dist/config/validate.js'

const warnings = []
Logger.add({
  level: 'trace',
  stream: {
    write(line) {
      const entry = JSON.parse(line)
      if (entry.levelName == 'warn') warnings.push(entry.msg)
    },
  },
})

const chunks = []
for await (const chunk of process.stdin) chunks.push(chunk)
const request = JSON.parse(Buffer.concat(chunks).toString('utf-8'))

let error = null
try {
  await validateConfig(request.config)
} catch (err) {
  error = err.message
}

writeSync(3, JSON.stringify({ error, warnings }))
