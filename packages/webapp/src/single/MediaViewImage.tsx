import { useEffect, useRef, useState } from 'react'
import type { Entry, Item } from '../api/models'
import { useAppConfig } from '../config/useAppConfig'
import { getLowerPreviewUrl, getPreviewSize } from '../utils/preview'
import { toAbsoluteUrl } from '../utils/toAbsoluteUrl'
import useBodyDimensions from '../utils/useBodyDimensions'
import { useClientRect } from '../utils/useClientRect'
import { MediaAnnotations } from './MediaAnnotations'

const layer = 'absolute inset-0 object-contain w-full h-full'

/** The smallest picture that fills the box at this zoom, or else the largest. */
function sourceFor(media: Entry | Item, box: DOMRect, original = '', zoom = 1) {
  const longest = Math.max(media.width, media.height)
  const needed = longest * Math.min(box.width / media.width, box.height / media.height) * zoom * devicePixelRatio
  const sources = media.previews.map(name => ({size: getPreviewSize(name), url: toAbsoluteUrl(`files/${name}`)}))
    .filter(source => source.size)
  if (original) sources.push({size: longest, url: original})
  sources.sort((a, b) => a.size - b.size)
  return (sources.find(source => source.size >= needed) ?? sources.at(-1))?.url
}

export function MediaViewImage({media, prev, next, zoomFactor = 1, showAnnotations, onError}: {
  media: Entry, prev?: Item, next?: Item, zoomFactor?: number, showAnnotations?: boolean, onError: () => void,
}) {
  const ref = useRef<HTMLImageElement>(null)
  const config = useAppConfig()
  const {width, height} = useBodyDimensions()
  const small = getLowerPreviewUrl(media.previews, Math.max(width, height) * devicePixelRatio / 4) || ''
  const box = useClientRect(ref)
  const [src, setSrc] = useState(small)
  const file = zoomFactor > 1 && !media.inTrash && media.files?.find(file => file.type === 'image' &&
    config.sources?.some(source => source.downloadable && source.indexName === file.index))
  const original = file ? toAbsoluteUrl(`api/sources/${encodeURIComponent(file.index)}/` +
    file.filename.split('/').map(encodeURIComponent).join('/')) : ''
  const best = box && media.width && media.height ? sourceFor(media, box, original, zoomFactor) : undefined

  useEffect(() => {
    if (!best || best === src) return
    if (!src) return setSrc(best)
    const image = new Image()
    image.onload = () => setSrc(best)
    image.src = best
    return () => { image.onload = null }
  }, [best])
  useEffect(() => {
    for (const item of [prev, next]) {
      const url = box && item && sourceFor(item, box)
      if (url) new Image().src = url
    }
  }, [prev, next, box])

  return <div className="relative w-full h-full">
    <img aria-hidden="true" alt="" className={layer} src={small} />
    <img ref={ref} alt={media.files?.[0]?.filename || 'Media image'} className={layer} src={src}
      onError={() => best && best !== src ? setSrc(best) : onError()} />
    {showAnnotations && <MediaAnnotations media={media} imgRef={ref} src={src} />}
  </div>
}
