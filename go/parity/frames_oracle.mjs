/**
 * Drives the real video frame stage with a recording frame extractor.
 *
 * The extractor itself builds ffmpeg commands through a library; what is
 * compared here is the gallery's own plumbing: which entries are processed,
 * what the extractor is asked for, and what is recorded back.
 *
 * The result is written to file descriptor 3.
 */
import { writeSync } from 'node:fs'
import { Readable } from 'node:stream'
import { pipeline } from 'node:stream/promises'

import Logger from '../../packages/logger/dist/node.js'

import { videoFrames } from '../../packages/extractor/dist/extract/video/video-frames.js'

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

const chunks = []
for await (const chunk of process.stdin) chunks.push(chunk)
const request = JSON.parse(Buffer.concat(chunks).toString('utf-8'))

const entryName = entry =>
  `${entry.sha1sum.substring(0, 7)}:${entry.indexName}:${entry.filename}`

const files = new Map()
const added = []
const storage = {
  hasFile: (entry, suffix) => files.get(entry.toString()).has(suffix),
  getEntryFilename: (entry, suffix) =>
    `/storage/${entry.sha1sum.substring(0, 2)}/${entry.sha1sum.substring(2, 4)}/${entry.sha1sum.substring(4)}-${suffix}`,
  getEntryDirname: entry =>
    `/storage/${entry.sha1sum.substring(0, 2)}/${entry.sha1sum.substring(2, 4)}`,
  getEntryBasename: (entry, suffix) => `${entry.sha1sum.substring(4)}-${suffix}`,
  addEntryBasename: (_entry, filename) => added.push(filename),
}

const requests = []
const videoFrameExtractor = (src, dir, filenamePattern, frameCount, cb) => {
  requests.push({ source: src, directory: dir, filenamePattern, frameCount })
  if (request.fail) {
    return cb(new Error('frame extraction failed'))
  }
  cb(null, request.produced)
}

const stream = videoFrames(storage, videoFrameExtractor, request.frameCount)

const entries = request.entries.map(source => {
  files.set(entryName(source), new Set(source.files))
  return { ...source, toString: () => entryName(source) }
})

await pipeline(Readable.from(entries), stream, async source => {
  for await (const _entry of source) {
    // drain
  }
})

// The marks the frame extractor would be given for this count.
const timemarks = new Array(request.frameCount)
  .fill(0)
  .map((_, i) => `${((100 * i) / request.frameCount).toFixed(1)}%`)

writeSync(3, JSON.stringify({ requests, added, logs, timemarks }))
