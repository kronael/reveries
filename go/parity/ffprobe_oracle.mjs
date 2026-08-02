/**
 * Drives the real video metadata gate. The ffprobe binary is not invoked: the
 * gate only reads the entry type and the stored metadata version.
 *
 * The result is written to file descriptor 3.
 */
import { writeSync } from 'node:fs'

import Logger from '../../packages/logger/dist/node.js'

import { ffprobe } from '../../packages/extractor/dist/extract/meta/ffprobe.js'

let upgrades = 0
Logger.add({
  level: 'trace',
  stream: {
    write(line) {
      if (JSON.parse(line).msg == 'Recreate ffprobe due extractor upgrade') upgrades++
    },
  },
})

const chunks = []
for await (const chunk of process.stdin) chunks.push(chunk)
const request = JSON.parse(Buffer.concat(chunks).toString('utf-8'))

const { test } = ffprobe({ hasFile: () => false }, '/nonexistent/ffprobe')

const tested = request.types.map((type, index) =>
  test({ type, meta: { ffprobe: request.metadata[index] } }),
)

writeSync(3, JSON.stringify({ tested, upgrades, suffix: 'ffprobe.json', version: 2 }))
