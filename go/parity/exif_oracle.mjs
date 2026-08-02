/**
 * Drives the real exif extractor gate. The vendored exiftool process is
 * started because create() owns it, but only the gate is exercised: the tag
 * payload depends on the binary version and is not compared.
 *
 * The result is written to file descriptor 3.
 */
import { writeSync } from 'node:fs'

import { exifPlugin } from '../../packages/extractor/dist/extract/meta/exiftool.js'

const chunks = []
for await (const chunk of process.stdin) chunks.push(chunk)
const request = JSON.parse(Buffer.concat(chunks).toString('utf-8'))

const context = {}
const manager = {
  getConfig: () => ({}),
  getContext: () => context,
  createLogger: () => ({ debug() {}, warn() {}, error() {}, trace() {} }),
}

const files = new Map()
const storage = {
  hasFile: (entry, suffix) => files.get(entry.key).has(suffix),
}

const extractor = exifPlugin(manager)
const { test } = await extractor.create(storage)

const tested = request.entries.map((entry, index) => {
  const key = `${index}`
  files.set(key, new Set(entry.files))
  return test({ key, type: request.types[index] })
})

await extractor.tearDown()
writeSync(3, JSON.stringify({ tested, suffix: 'exif.json' }))
