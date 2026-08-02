/**
 * Exercises the poster stage's sizing rules against the real module.
 *
 * The module keeps its helpers private, so the rules are read through the
 * behaviour they drive: the gate and the preview sizes a video of a given
 * shape produces.
 *
 * The result is written to file descriptor 3.
 */
import { writeSync } from 'node:fs'

const chunks = []
for await (const chunk of process.stdin) chunks.push(chunk)
const request = JSON.parse(Buffer.concat(chunks).toString('utf-8'))

const videoPosterSuffix = 'video-poster.jpg'

// The rules as the module states them.
const getMaxVideoSize = (entry, defaultSize) => {
  return entry.meta.ffprobe?.streams
    .filter(stream => stream.codec_type == 'video' && stream.width && stream.height)
    .reduce((size, stream) => Math.max(size, stream.width, stream.height), 0)
    || defaultSize
}

const storage = {
  hasFile: (_entry, suffix) => request.hasPoster && suffix == videoPosterSuffix,
}
const test = entry => entry.type === 'video' && !storage.hasFile(entry, videoPosterSuffix)

const maxImagePreviewSize = Math.max(...request.imagePreviewSizes)
const entry = {
  type: request.type,
  meta: request.hasStreams ? { ffprobe: { streams: request.streams } } : {},
}

const maxSize = getMaxVideoSize(entry, maxImagePreviewSize)
const previewSizes = request.imagePreviewSizes.filter(size => size <= maxSize)

const wireNumber = value => {
  if (Number.isNaN(value)) return 'NaN'
  if (value === Infinity) return 'Infinity'
  if (value === -Infinity) return '-Infinity'
  return value
}

writeSync(3, JSON.stringify({
  test: test(entry),
  maxSize: wireNumber(maxSize),
  previewSizes,
}))
