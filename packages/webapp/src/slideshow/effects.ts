import type { Transition } from '../api/models'
import { animate, endpoint, OPEN, type Box, type Outcome, type Paint } from '../graphics/transition'

const grow = (box: Box, scale: number): Box => ({x: box.x - box.width * (scale - 1) / 2,
  y: box.y - box.height * (scale - 1) / 2, width: box.width * scale, height: box.height * scale})

export const effects: Record<string, (t: number, plan: Transition, from: Paint, to: Paint) => Paint[]> = {
  wipe: (t, plan, from, to) => [from, {...to, mask: [plan.direction * 0.7071, 0.7071, t * 3.14 - 1.42, 0.3]}],
  zoom: (t, plan, from, to) => [{...from, box: grow(from.box, 1 + 0.08 * plan.amount * t)},
    {...to, box: grow(to.box, 1 + 0.08 * plan.amount * (1 - t)), alpha: t}],
}

const isValid = (plan?: Transition): plan is Transition =>
  !!plan && plan.ms > 0 && plan.ms <= 600 && plan.amount >= 0 && plan.amount <= 1

export async function run(plan: Transition | undefined, outgoing: HTMLImageElement,
  incoming: HTMLImageElement): Promise<Outcome> {
  const effect = isValid(plan) && effects[plan.id]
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
