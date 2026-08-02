/**
 * Reads a media file with the real vendored exiftool and reports the tags the
 * pipeline consumes.
 *
 * The whole payload is not compared: it carries file system state and the
 * tool's own version, which change with the environment rather than with the
 * port. The tags listed here are the ones the gallery reads.
 *
 * The result is written to file descriptor 3.
 */
import { writeSync } from 'node:fs'

import { ExifTool } from '../../packages/extractor/node_modules/exiftool-vendored/dist/ExifTool.js'

// The date tags are read but not compared: this reader infers a timezone from
// the coordinates and renders the date in it, which is its own behaviour
// rather than the binary's. See BUGS.md RV19.
const featureTags = [
  'Make', 'Model', 'ISO', 'FNumber', 'FocalLength', 'ExposureTime',
  'GPSPosition', 'GPSLatitude', 'GPSLongitude', 'ImageWidth', 'ImageHeight',
  'Orientation', 'MIMEType', 'FileType',
]

const chunks = []
for await (const chunk of process.stdin) chunks.push(chunk)
const request = JSON.parse(Buffer.concat(chunks).toString('utf-8'))

const exiftool = new ExifTool({ taskTimeoutMillis: 20000 })
let features = {}
let error = null
try {
  const tags = await exiftool.read(request.file)
  for (const name of featureTags) {
    if (typeof tags[name] == 'undefined') continue
    const value = tags[name]
    // A parsed date carries its own object shape; its rendered form is what
    // the pipeline stores.
    features[name] = typeof value == 'object' && value !== null ? String(value) : value
  }
} catch (err) {
  error = err.message
}
await exiftool.end()

writeSync(3, JSON.stringify({ features, error }))
process.exit(0)
