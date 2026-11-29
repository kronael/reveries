import type { Transition } from '../api/models'
import { animate, endpoint, OPEN, type Box, type Outcome, type Paint } from '../graphics/transition'

const grow = (box: Box, scale: number): Box => ({x: box.x - box.width * (scale - 1) / 2,
  y: box.y - box.height * (scale - 1) / 2, width: box.width * scale, height: box.height * scale})

function slice(paint: Paint, left: number, right: number): Paint[] {
  const x = Math.max(left, paint.box.x)
  const width = Math.min(right, paint.box.x + paint.box.width) - x
  if (width <= 0) return []
  return [{...paint, box: {...paint.box, x, width}, crop: {...paint.crop,
    x: paint.crop.x + (x - paint.box.x) / paint.box.width * paint.crop.width,
    width: width / paint.box.width * paint.crop.width}}]
}

function aperture(t: number, from: Paint, to: Paint) {
  const left = Math.min(from.box.x, to.box.x)
  const right = Math.max(from.box.x + from.box.width, to.box.x + to.box.width)
  const middle = (left + right) / 2
  const radius = (right - left) / 2 * t * t * (3 - 2 * t)
  return [...slice(from, left, middle - radius), ...slice(from, middle + radius, right),
    ...slice(to, middle - radius, middle + radius)]
}

export const effects: Record<string, (t: number, plan: Transition, from: Paint, to: Paint) => Paint[]> = {
  wipe: (t, plan, from, to) => [{...from, alpha: 1 - t},
    {...to, mask: [plan.direction * 0.7071, 0.7071, t * 3.14 - 1.42, 0.3]}],
  zoom: (t, plan, from, to) => [{...from, alpha: 1 - t, box: grow(from.box, 1 + 0.08 * plan.amount * t)},
    {...to, box: grow(to.box, 1 + 0.08 * plan.amount * (1 - t)), alpha: t}],
  aperture: (t, plan, from, to) => plan.direction === 1 ? aperture(t, from, to) : aperture(1 - t, to, from),
  dip: (t, _plan, from, to) => {
    const progress = t * t * (3 - 2 * t)
    return [{...from, alpha: (1 - progress) ** 2}, {...to, alpha: progress ** 2}]
  },
}

const isValid = (plan?: Transition): plan is Transition =>
  !!plan && plan.ms > 0 && plan.ms <= 600 && plan.amount >= 0 && plan.amount <= 1 &&
  (plan.direction === 1 || plan.direction === -1)

export function drift(image: HTMLImageElement, plan: Transition | undefined, ms: number) {
  if (!isValid(plan) || ms <= 0) return null
  image.style.transformOrigin = plan.direction === 1 ? '20% 50%' : '80% 50%'
  return image.animate([{transform: 'scale(1)'}, {transform: 'scale(.975)'}], {duration: ms, fill: 'forwards'})
}

export async function run(plan: Transition | undefined, outgoing: HTMLImageElement,
  incoming: HTMLImageElement): Promise<Outcome> {
  const effect = isValid(plan) && Object.hasOwn(effects, plan.id) && effects[plan.id]
  if (effect) {
    const [from, to] = [outgoing, incoming].map((image, region) =>
      ({region, ...endpoint(image, image.naturalWidth, image.naturalHeight), alpha: 1, mask: OPEN}))
    const images = [outgoing, incoming]
    const outcome = await animate(images, plan.ms, t => effect(t, plan, from, to),
      () => images.forEach(image => { image.style.visibility = 'hidden' }))
    images.forEach(image => { image.style.visibility = '' })
    if (outcome !== 'failed') return outcome
  }
  return outgoing.animate([{opacity: 1}, {opacity: 0}], isValid(plan) && plan.id === 'fade' ? plan.ms : 200)
    .finished.then(() => 'done', () => 'cancelled')
}
