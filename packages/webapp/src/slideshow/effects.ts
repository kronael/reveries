import type { Transition } from '../api/models'
import { endpoint } from '../graphics/lifecycle'
import { animate, OPEN, type Box, type Paint } from '../graphics/transition'

const grow = (box: Box, scale: number): Box => ({x: box.x - box.width * (scale - 1) / 2,
  y: box.y - box.height * (scale - 1) / 2, width: box.width * scale, height: box.height * scale})

export const effects: Record<string, (t: number, plan: Transition, from: Paint, to: Paint) => Paint[]> = {
  wipe: (t, plan, from, to) => [from, {...to, mask: [plan.direction * 0.7071, 0.7071, t * 3.14 - 1.42, 0.3]}],
  zoom: (t, plan, from, to) => [{...from, box: grow(from.box, 1 + 0.08 * plan.amount * t)},
    {...to, box: grow(to.box, 1 + 0.08 * plan.amount * (1 - t)), alpha: t}],
}

export function run(plan: Transition | undefined, outgoing: HTMLImageElement, incoming: HTMLImageElement,
  shown: () => void) {
  const effect = plan && effects[plan.id]
  if (!effect || !(plan.ms > 0 && plan.ms <= 600 && plan.amount >= 0 && plan.amount <= 1)) return Promise.resolve(false)
  const [from, to] = [outgoing, incoming].map((image, region) =>
    ({region, ...endpoint(image, image.naturalWidth, image.naturalHeight), alpha: 1, mask: OPEN}))
  return animate([outgoing, incoming], plan.ms, t => effect(t, plan, from, to), shown)
}
