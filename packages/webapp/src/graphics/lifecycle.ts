import { animate, cancel, coverCrop, FULL, OPEN, warm, type Box } from './transition'

interface Source { image: HTMLImageElement, id: string, box: Box, crop: Box }

let pending: {sources: Source[], key: string, duration: number, deadline: number} | null = null

export function isMotionAllowed(reduceMotion: boolean) {
  return !reduceMotion && !matchMedia('(prefers-reduced-motion: reduce)').matches
}

const isDecoded = (image: HTMLImageElement) => image.complete && image.naturalWidth > 0
const isContained = (image: HTMLImageElement) => getComputedStyle(image).objectFit === 'contain'

export function endpoint(image: HTMLImageElement, width: number, height: number) {
  const rect = image.getBoundingClientRect()
  if (!isContained(image)) return {box: rect, crop: coverCrop(width, height, rect)}
  const scale = Math.min(rect.width / width, rect.height / height)
  return {box: {x: rect.x + (rect.width - width * scale) / 2, y: rect.y + (rect.height - height * scale) / 2,
    width: width * scale, height: height * scale}, crop: FULL}
}

export function leave(images: HTMLImageElement[], key: string, duration: number) {
  cancel()
  const sources = images.filter(isDecoded).map(image =>
    ({image, id: image.dataset.id!, ...endpoint(image, image.naturalWidth, image.naturalHeight)}))
  pending = sources.length && warm() ? {sources, key, duration, deadline: performance.now() + 120} : null
}

function lift(box: Box, x: number, y: number): Box {
  const dx = box.x + box.width / 2 - x
  const dy = box.y + box.height / 2 - y
  const length = Math.hypot(dx, dy) || 1
  return {x: box.x + dx / length * 8 - box.width * 0.0125, y: box.y + dy / length * 8 - box.height * 0.0125,
    width: box.width * 1.025, height: box.height * 1.025}
}

export const mix = (from: Box, to: Box, t: number): Box => ({x: from.x + (to.x - from.x) * t,
  y: from.y + (to.y - from.y) * t, width: from.width + (to.width - from.width) * t,
  height: from.height + (to.height - from.height) * t})

const ease = (t: number) => 1 - (1 - t) ** 3

interface Cell { from: Box, via?: Box, to: Box, fromCrop: Box, toCrop: Box }

function place(cell: Cell, t: number): [Box, Box] {
  if (!cell.via) return [mix(cell.from, cell.to, ease(t)), mix(cell.fromCrop, cell.toCrop, ease(t))]
  if (t < 0.2) return [mix(cell.from, cell.via, t / 0.2), cell.fromCrop]
  const settle = ease((t - 0.2) / 0.8)
  return [mix(cell.via, cell.to, settle), mix(cell.fromCrop, cell.toCrop, settle)]
}

function play(pairs: {source: Source, target: HTMLImageElement}[], duration: number) {
  const boxes = pairs.map(pair => pair.source.box)
  const x = (Math.min(...boxes.map(box => box.x)) + Math.max(...boxes.map(box => box.x + box.width))) / 2
  const y = (Math.min(...boxes.map(box => box.y)) + Math.max(...boxes.map(box => box.y + box.height))) / 2
  const cells: Cell[] = pairs.map(({source, target}) => {
    const {box, crop} = endpoint(target, source.image.naturalWidth, source.image.naturalHeight)
    return {from: source.box, via: pairs.length > 1 ? lift(source.box, x, y) : undefined,
      to: box, fromCrop: source.crop, toCrop: crop}
  })
  const targets = pairs.map(pair => pair.target.closest<HTMLElement>('[data-transition]') ?? pair.target)
  addEventListener('resize', cancel)
  addEventListener('scroll', cancel, true)
  const frame = (t: number) => cells.map((cell, region) => {
    const [box, crop] = place(cell, t)
    return {region, box, crop, alpha: 1, mask: OPEN}
  })
  void animate(pairs.map(pair => pair.source.image), duration, frame, () => targets.forEach(target => { target.style.visibility = 'hidden' }))
    .then(() => {
      targets.forEach(target => { target.style.visibility = '' })
      removeEventListener('resize', cancel)
      removeEventListener('scroll', cancel, true)
    })
}

export function land(key: string, find: (id: string) => HTMLImageElement | null | undefined) {
  const attempt = pending
  if (!attempt || attempt.key !== key) return
  if (performance.now() > attempt.deadline) { pending = null; return }
  const pairs = attempt.sources.flatMap(source => {
    const target = find(source.id)
    const rect = target?.getBoundingClientRect()
    return target && rect!.bottom > 0 && rect!.top < innerHeight ? [{source, target}] : []
  })
  if (!pairs.length) return
  pending = null
  const {duration, deadline} = attempt
  const ready = () => pairs.filter(pair => isDecoded(pair.target) || isContained(pair.target))
  if (ready().length) return play(ready(), duration)
  const timer = setTimeout(() => pairs.forEach(pair => pair.target.removeEventListener('load', loaded)),
    deadline - performance.now())
  function loaded() {
    clearTimeout(timer)
    pairs.forEach(pair => pair.target.removeEventListener('load', loaded))
    play(ready(), duration)
  }
  pairs.forEach(pair => pair.target.addEventListener('load', loaded))
}
