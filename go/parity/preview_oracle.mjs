/**
 * Exercises the real preview stage: the extension rules and the resize plan.
 *
 * The plan is read by driving the real resize with a recording resizer and a
 * storage that reports which previews exist, so what is compared is which
 * previews are rendered and what each is rendered from.
 *
 * The result is written to file descriptor 3.
 */
import { writeSync } from 'node:fs'

import {
  fileExtension,
  isSupportedImage,
  resizeImage,
  getMaxImageSizeBy,
} from '../../packages/extractor/dist/extract/image/image-preview.js'

const chunks = []
for await (const chunk of process.stdin) chunks.push(chunk)
const request = JSON.parse(Buffer.concat(chunks).toString('utf-8'))

const extensions = request.filenames.map(fileExtension)
const supported = request.filenames.map(filename => !!isSupportedImage({ filename }))

const existing = new Set(request.existing)
const suffixOf = size => `image-preview-${size}.jpg`
const sizeOfFile = file => {
  const match = /image-preview-(\d+)\.jpg/.exec(file)
  return match ? Number(match[1]) : 0
}

const steps = []
const storage = {
  hasFile: (_entry, suffix) => existing.has(sizeOfFile(suffix)),
  createLocalFile: async (_entry, suffix) => ({
    file: `/local/${suffix}`,
    commit: async () => {},
    release: async () => {},
  }),
}

const imageResizer = async (src, dst, size) => {
  steps.push({ size, fromSize: sizeOfFile(src), existing: false })
}

const entry = { filename: 'photo.jpg', type: 'image' }
const created = await resizeImage(
  storage,
  imageResizer,
  entry,
  '/original/photo.jpg',
  request.previewSizes,
  suffixOf,
)

writeSync(3, JSON.stringify({
  extensions,
  supported,
  skipped: created.length === 0 && steps.length === 0,
  created,
  steps,
  maxSize: getMaxImageSizeBy(
    request.exifWidth && request.exifHeight
      ? { ImageWidth: request.exifWidth, ImageHeight: request.exifHeight }
      : undefined,
  ),
}))
