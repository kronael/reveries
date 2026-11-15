import { useState, useEffect, useLayoutEffect, useRef, useMemo } from "react";
import { land, leave } from '../graphics/lifecycle'

import { getLowerPreviewUrl } from '../utils/preview'
import { usePreviewSize } from "./usePreviewSize";
import { useClientRect } from '../utils/useClientRect'
import { MediaAnnotations } from "./MediaAnnotations";
import { useAppConfig } from "../config/useAppConfig";
import { toAbsoluteUrl } from '../utils/toAbsoluteUrl'

type MediaPreview = {
  size: number
  url: string
}

export const MediaViewImage = (props) => {
  const imgRef = useRef<HTMLImageElement>(null);
  const smallRef = useRef<HTMLImageElement>(null);
  const appConfig = useAppConfig()

  const { media, prev, next, showAnnotations, zoomFactor = 1, query, motion } = props;
  const { previews } = props.media;
  const previewSize = usePreviewSize()
  const smallUrl = getLowerPreviewUrl(previews, previewSize / 4) || ''

  const downloadableIndices = useMemo(() => {
    const indices = appConfig.sources?.filter(s => s.downloadable && s.indexName).map(s => s.indexName) || []
    return indices as string[]
  }, [appConfig])

  const imgRect = useClientRect(imgRef);
  const src = useZoomableSrc(imgRect, media, downloadableIndices, zoomFactor, smallUrl)
  usePrevNextLoading(prev, next, imgRect)
  const closing = useRef({key: '', allowed: false})
  closing.current = {key: query, allowed: zoomFactor === 1 && motion}
  const arrive = () => land(`view:${media.id}`, () => imgRef.current?.complete ? imgRef.current : smallRef.current)
  useLayoutEffect(() => {
    arrive()
    const image = imgRef.current!
    const small = smallRef.current!
    return () => {
      if (closing.current.allowed) leave([image.complete && image.naturalWidth ? image : small], closing.current.key, 180)
    }
  }, [])

  return (
    <>
      <div className="relative w-full h-full" data-transition>
        <img ref={smallRef} data-id={media.id} onLoad={arrive} aria-hidden="true" alt="" className="absolute object-contain w-full h-full -translate-x-1/2 -translate-y-1/2 top-1/2 left-1/2" src={smallUrl} />
        <img ref={imgRef} data-id={media.id} onLoad={arrive} alt={media.files?.[0]?.filename || 'Media image'} className="absolute object-contain w-full h-full -translate-x-1/2 -translate-y-1/2 top-1/2 left-1/2" src={src} />
        {showAnnotations && <MediaAnnotations media={props.media} imgRef={imgRef} src={src} />}
      </div>
    </>
  )
}

function getMediaPreviews(media, downloadableIndices: string[] = []) {
  const mediaPreviews: MediaPreview[] = media.previews.reduce((result: MediaPreview[], url: string) => {
    const match = url.match(/image-preview-(\d+)\./)
    if (!match) {
      return result
    }
    const size = +match[1]
    const hasSize = !!result.find(preview => preview.size == size)
    if (!hasSize) {
      result.push({size: +match[1], url: toAbsoluteUrl(`files/${url}`)})
    }
    return result
  }, [] as MediaPreview[])

  if (downloadableIndices.length) {
    const file = media.files?.find(file => file.type == 'image' && downloadableIndices.includes(file.index))
    if (file) {
      const size = Math.max(media.height, media.width)
      const filename = file.filename.split('/').map(encodeURIComponent).join('/')
      const url = `api/sources/${encodeURIComponent(file.index)}/${filename}`
      mediaPreviews.push({size, url: toAbsoluteUrl(url)})
    }
  }

  mediaPreviews.sort((a, b) => a.size - b.size)
  return mediaPreviews
}

function getRequiredMediaPreview(previews: MediaPreview[], requiredSize: number) {
  if (previews.length == 0) {
    return null
  }
  const preview = previews.find(p => p.size >= requiredSize)
  if (preview) {
    return preview
  }

  return previews[previews.length - 1]
}

function getRequiredSize(rect: {width: number, height: number}, media: {width: number, height: number}, zoomFactor: number = 1) {
  const rectRatio = rect.width / rect.height
  const mediaRatio = media.width / media.height

  let rectScale: number
  if (rectRatio > mediaRatio) {
    rectScale = rect.height / media.height
  } else {
    rectScale = rect.width / media.width
  }

  const scale = rectScale * zoomFactor * (window.devicePixelRatio || 1)
  let requiredSize: number
  if (mediaRatio > 1) {
    requiredSize = media.width * scale
  } else {
    requiredSize = media.height * scale
  }

  return requiredSize
}

function useZoomableSrc(imgRect: DOMRect | null, media: any, downloadableIndices: string[], zoomFactor, initialSrc: string) {
  const [src, setSrc] = useState(initialSrc)

  useEffect(() => {
    if (!imgRect || !media?.width || !media?.height) {
      return
    }

    const requiredSize = getRequiredSize(imgRect, media, zoomFactor)
    const previews = getMediaPreviews(media, zoomFactor > 1 ? downloadableIndices : [])
    const preview = getRequiredMediaPreview(previews, requiredSize)
    if (!preview || preview.url == src) {
      return
    }

    function handleLoad() {
      if (!preview) {
        return
      }
      setSrc(preview.url)
    }

    const img = new Image()
    img.addEventListener('load', handleLoad)
    img.src = preview.url

    return () => {
      img.removeEventListener('load', handleLoad)
    }
  }, [imgRect, media, zoomFactor]);

  return src
}

function usePrevNextLoading(prev, next, imgRect) {
  useEffect(() => {
    if (!imgRect) {
      return
    }

    function loadPreview(media) {
      if (!media) {
        return
      }

      const requiredSize = getRequiredSize(imgRect, media)
      const previews = getMediaPreviews(media)
      const preview = getRequiredMediaPreview(previews, requiredSize)

      if (preview) {
        const img = new Image()
        img.src = preview.url
      }
    }

    loadPreview(prev)
    loadPreview(next)
  }, [prev, next, imgRect])
}
