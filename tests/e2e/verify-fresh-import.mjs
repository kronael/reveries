import { readFileSync, statSync } from 'node:fs'
import { execFileSync } from 'node:child_process'
import path from 'node:path'
import { gunzipSync } from 'node:zlib'

const [databaseFile, storageDir, expectedFile] = process.argv.slice(2)
if (!databaseFile || !storageDir || !expectedFile) {
  console.error('Failed: usage: verify-fresh-import.mjs <database> <storage> <expected>')
  process.exit(1)
}

const expected = JSON.parse(readFileSync(expectedFile, 'utf8'))
const database = JSON.parse(gunzipSync(readFileSync(databaseFile)))
if (database.type !== 'home-gallery/database@1.3.0') {
  throw new Error(`database type is ${database.type}`)
}

const entries = new Map(database.data.map(entry => [entry.files[0].filename, entry]))
if (entries.size !== expected.initial.length) {
  throw new Error(`fresh import contains ${entries.size} entries`)
}

const artifact = (id, suffix) => path.join(
  storageDir,
  id.slice(0, 2),
  id.slice(2, 4),
  `${id.slice(4)}-${suffix}`,
)

const requireFile = filename => {
  const status = statSync(filename)
  if (!status.isFile() || status.size === 0) throw new Error(`artifact is empty: ${filename}`)
}

for (const item of expected.initial) {
  const entry = entries.get(item.filename)
  if (!entry) throw new Error(`database omits ${item.filename}`)
  if (entry.id !== item.id || entry.type !== item.type) {
    throw new Error(`identity mismatch for ${item.filename}: ${entry.id}/${entry.type}`)
  }
  const embedding = entry.semanticEmbedding
  if (!embedding || embedding.model !== expected.model ||
      embedding.version !== expected.version ||
      embedding.revision !== expected.revision ||
      embedding.dimensions !== expected.dimensions ||
      embedding.data.length !== expected.dimensions) {
    throw new Error(`embedding identity mismatch for ${item.filename}`)
  }
  if (!Array.isArray(entry.previews) || entry.previews.length === 0) {
    throw new Error(`previews are absent for ${item.filename}`)
  }
  requireFile(artifact(item.id, 'exif.json'))
  requireFile(artifact(item.id, 'semantic-embeddings.json'))
  const preview = artifact(item.id, item.type === 'video'
    ? 'image-preview-128.jpg' : 'image-preview-800.jpg')
  requireFile(preview)
  if (item.type === 'video') {
    const dimensions = JSON.parse(execFileSync('ffprobe', [
      '-v', 'error', '-select_streams', 'v:0',
      '-show_entries', 'stream=width,height', '-of', 'json', preview,
    ], { encoding: 'utf8', timeout: 10_000 })).streams[0]
    if (dimensions.width !== 128 || dimensions.height !== 72) {
      throw new Error(`video poster dimensions are ${dimensions.width}x${dimensions.height}`)
    }
    requireFile(artifact(item.id, 'ffprobe.json'))
    requireFile(artifact(item.id, 'video-preview-720.mp4'))
    if (!entry.previews.some(name => name.endsWith('-video-preview-720.mp4'))) {
      throw new Error(`playable video preview is absent for ${item.filename}`)
    }
  }
}

console.log(`verified fresh import: ${entries.size} entries with pinned artifacts`)
