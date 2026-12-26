import { useAppContext } from '../AppContext'
import { useEffect, useState, type RefObject } from 'react'
import type { Entry, Face } from '../api/models'
import { useClientRect } from '../utils/useClientRect'
import { faceLabel } from './face-label'
import { photosPath } from '../routes'

export function MediaAnnotations({media, imgRef, src}: {
  media: Entry, imgRef: RefObject<HTMLImageElement | null>, src?: string,
}) {
  const rect = useClientRect(imgRef)
  const {go} = useAppContext()
  const [natural, setNatural] = useState({width: media.width, height: media.height})
  useEffect(() => {
    const image = imgRef.current
    if (!image) return
    const update = () => {
      if (image.naturalWidth && image.naturalHeight)
        setNatural({width: image.naturalWidth, height: image.naturalHeight})
    }
    update()
    image.addEventListener('load', update)
    return () => image.removeEventListener('load', update)
  }, [imgRef, src])
  if (!rect || !natural.width || !natural.height) return null
  const scale = Math.min(rect.width / natural.width, rect.height / natural.height)
  const width = natural.width * scale
  const height = natural.height * scale
  const style = (box: Face) => ({
    top: (rect.height - height) / 2 + (box.y || 0) * height,
    left: (rect.width - width) / 2 + (box.x || 0) * width,
    width: (box.width || 0) * width, height: (box.height || 0) * height,
  })
  return <div className="annotations">
    {media.faces?.map((face, index) => <button key={index} className="annotation"
      style={style(face)} onClick={() => go(photosPath(`face:${media.id}.${index}`))}>
      {faceLabel(face)}
    </button>)}
    {media.objects?.map((object, index) => <span key={index} className="annotation object"
      style={style(object)}>{object.class}</span>)}
  </div>
}
