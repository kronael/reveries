/**
 * Exercises the real raw preview exif stage: which entries it selects and what
 * it stores for each.
 *
 * The stage is driven with a storage that reports which files exist and
 * records what is written, and an exif reader that returns fixed tags or
 * fails, so what is compared is the selection and the stored result.
 *
 * The result is written to file descriptor 3.
 */
import { writeSync } from 'node:fs'

import { rawPreviewExif } from '../../packages/extractor/dist/extract/meta/raw-preview-exif.js'

const chunks = []
for await (const chunk of process.stdin) chunks.push(chunk)
const request = JSON.parse(Buffer.concat(chunks).toString('utf-8'))

const results = []
for (const testCase of request.cases) {
  const existing = new Set(testCase.existing ?? [])
  const written = []
  const released = []

  const storage = {
    hasFile: (_entry, suffix) => existing.has(suffix),
    createLocalFile: async (_entry, suffix) => ({
      file: `/local/${suffix}`,
      release: () => released.push(suffix),
    }),
    writeFile: async (_entry, suffix, data) => {
      written.push({ suffix, data })
    },
  }

  const exifTool = {
    read: async file => {
      if (testCase.readFails) {
        throw new Error(`cannot read ${file}`)
      }
      return { SourceFile: file, Make: 'TestCam' }
    },
  }

  const stage = rawPreviewExif(storage, exifTool)
  const entry = { filename: testCase.filename ?? 'a.raw' }
  const selected = !!stage.test(entry)

  let failure = null
  if (selected) {
    await stage.task(entry).catch(err => {
      failure = String(err?.name ?? 'Error')
    })
  }

  results.push({ selected, written, released, failure })
}

writeSync(3, JSON.stringify({ results }))
process.exit(0)
