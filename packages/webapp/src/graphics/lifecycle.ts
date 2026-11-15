import { animate, cancel, coverCrop, warm, type Box, type Cell } from './transition'

interface Source { image: HTMLImageElement, id: string, rect: DOMRect }

let pending: {sources: Source[], query: string, deadline: number} | null = null

export function isMotionAllowed(reduceMotion: boolean) {
  return !reduceMotion && !matchMedia('(prefers-reduced-motion: reduce)').matches
}

export function leave(card: Element, query: string) {
  cancel()
  const sources = [...card.querySelectorAll<HTMLImageElement>('img[data-id]')]
    .filter(image => image.complete && image.naturalWidth > 0)
    .map(image => ({image, id: image.dataset.id!, rect: image.getBoundingClientRect()}))
  pending = sources.length && warm() ? {sources, query, deadline: performance.now() + 120} : null
}

function lift(rect: DOMRect, x: number, y: number): Box {
  const dx = rect.x + rect.width / 2 - x
  const dy = rect.y + rect.height / 2 - y
  const length = Math.hypot(dx, dy) || 1
  return {x: rect.x + dx / length * 8 - rect.width * 0.0125, y: rect.y + dy / length * 8 - rect.height * 0.0125,
    width: rect.width * 1.025, height: rect.height * 1.025}
}

function play(pairs: {source: Source, target: HTMLImageElement}[]) {
  const rects = pairs.map(pair => pair.source.rect)
  const x = (Math.min(...rects.map(rect => rect.left)) + Math.max(...rects.map(rect => rect.right))) / 2
  const y = (Math.min(...rects.map(rect => rect.top)) + Math.max(...rects.map(rect => rect.bottom))) / 2
  const cells: Cell[] = pairs.map(({source, target}) => {
    const to = target.getBoundingClientRect()
    const {naturalWidth: width, naturalHeight: height} = source.image
    return {image: source.image, from: source.rect, via: lift(source.rect, x, y), to,
      fromCrop: coverCrop(width, height, source.rect), toCrop: coverCrop(width, height, to)}
  })
  const targets = pairs.map(pair => pair.target)
  addEventListener('resize', cancel)
  addEventListener('scroll', cancel, true)
  void animate(cells, 200, () => targets.forEach(target => { target.style.visibility = 'hidden' })).then(() => {
    targets.forEach(target => { target.style.visibility = '' })
    removeEventListener('resize', cancel)
    removeEventListener('scroll', cancel, true)
  })
}

export function land(query: string) {
  const attempt = pending
  if (!attempt || attempt.query !== query) return
  if (performance.now() > attempt.deadline) { pending = null; return }
  const pairs = attempt.sources.flatMap(source => {
    const target = document.querySelector<HTMLImageElement>(`[data-photo="${source.id}"] img`)
    const rect = target?.getBoundingClientRect()
    return target && rect!.bottom > 0 && rect!.top < innerHeight ? [{source, target}] : []
  })
  if (!pairs.length) return
  pending = null
  const ready = () => pairs.filter(pair => pair.target.complete && pair.target.naturalWidth > 0)
  if (ready().length) return play(ready())
  const timer = setTimeout(() => pairs.forEach(pair => pair.target.removeEventListener('load', loaded)),
    attempt.deadline - performance.now())
  function loaded() {
    clearTimeout(timer)
    pairs.forEach(pair => pair.target.removeEventListener('load', loaded))
    play(ready())
  }
  pairs.forEach(pair => pair.target.addEventListener('load', loaded))
}
