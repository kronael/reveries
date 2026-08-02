/**
 * Runs the real configuration reader.
 *
 * The result is written to file descriptor 3.
 */
import { writeSync } from 'node:fs'

import { readConfig, readData } from '../../packages/cli/dist/config/read.js'

const chunks = []
for await (const chunk of process.stdin) chunks.push(chunk)
const request = JSON.parse(Buffer.concat(chunks).toString('utf-8'))

let error = null
let config = null
try {
  config = request.configFile
    ? await readConfig(request.configFile, request.env)
    : readData(request.raw, !!request.yaml, request.baseDir, request.env)
} catch (err) {
  error = err.message
}

writeSync(3, JSON.stringify({ error, config }))
