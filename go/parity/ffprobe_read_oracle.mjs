/**
 * Probes a video with the real extractor and reports what it would store.
 *
 * The probed file's own path is stripped: it describes where the file happened
 * to be rather than what it contains.
 *
 * The result is written to file descriptor 3.
 */
import { writeSync } from 'node:fs'
import { ffprobe } from '../../packages/extractor/dist/extract/meta/ffprobe.js'

const chunks = []
for await (const chunk of process.stdin) chunks.push(chunk)
const request = JSON.parse(Buffer.concat(chunks).toString('utf-8'))

const writes = []
const storage = {
  hasFile: () => false,
  writeFile: async (_entry, _suffix, data) => {
    writes.push(data)
  },
}

const { test, task } = ffprobe(storage, request.ffprobe)
const entry = {
  type: 'video',
  meta: {},
  getFile: async () => request.file,
  toString: () => 'fixture',
}

let error = null
if (test(entry)) {
  try {
    await task(entry)
  } catch (err) {
    error = err.message
  }
}

const data = writes[0] ?? null
if (data?.format) {
  delete data.format.filename
}

writeSync(3, JSON.stringify({ data, error }))
process.exit(0)
