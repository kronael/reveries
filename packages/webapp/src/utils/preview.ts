import { toAbsoluteUrl } from './toAbsoluteUrl'

export const getPreviewSize = (preview: string) => Number(preview.match(/image-preview-(\d+)\./)?.[1] || 0)
export const byPreviewSize = (a: string, b: string) => getPreviewSize(b) - getPreviewSize(a)

export function getLowerPreviewUrl(previews: string[] = [], size: number) {
  const preview = previews.filter(value => getPreviewSize(value) > 0 && getPreviewSize(value) <= size)
    .sort(byPreviewSize)[0]
  return preview ? toAbsoluteUrl(`files/${preview}`) : false
}

export function getHigherPreviewUrl(previews: string[] = [], size: number) {
  const preview = previews.filter(value => getPreviewSize(value) >= size).sort(byPreviewSize).at(-1)
  return preview ? toAbsoluteUrl(`files/${preview}`) : getLowerPreviewUrl(previews, size)
}
