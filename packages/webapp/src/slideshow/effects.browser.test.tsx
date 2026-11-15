import { afterEach, describe, expect, it } from 'vitest'
import type { Transition } from '../api/models'
import { cancel, draw, FULL, OPEN, start, type Paint } from '../graphics/transition'
import { picture, pixel } from '../test/webgl'
import { effects, run } from './effects'

const RED = [255, 0, 0, 255]
const BLUE = [0, 0, 255, 255]
const plan = (id: string, amount = 0.5, ms = 300): Transition => ({from: 'a', id, ms, seed: 1, amount, direction: 1})
const whole = (region: number): Paint =>
  ({region, box: {x: 0, y: 0, width: innerWidth, height: innerHeight}, crop: FULL, alpha: 1, mask: OPEN})

afterEach(() => cancel())

/** The slideshow effects draw both photos on the shared surface and end on the incoming photo. */
describe('slideshow effects', () => {
  /** A wipe reveals the incoming photo from one corner along a soft diagonal. */
  it('wipes from the lower left to the upper right', async () => {
    start([await picture(20, 20, ['#f00']), await picture(20, 20, ['#00f'])])
    const frame = (t: number) => draw(effects.wipe(t, plan('wipe'), whole(0), whole(1)))
    frame(0)
    expect([pixel(100, 650), pixel(900, 50)]).toEqual([RED, RED])
    frame(0.5)
    expect([pixel(100, 650), pixel(900, 50)]).toEqual([BLUE, RED])
    frame(1)
    expect([pixel(100, 650), pixel(900, 50), pixel(500, 350)]).toEqual([BLUE, BLUE, BLUE])
  })

  /** A zoom grows the outgoing photo at most eight percent and settles the incoming one exactly. */
  it('dissolves within the zoom bounds', () => {
    const [from, to] = effects.zoom(1, plan('zoom', 1), whole(0), whole(1))
    expect(from.box.width / innerWidth).toBeCloseTo(1.08)
    expect([to.box.width, to.alpha]).toEqual([innerWidth, 1])
    const [, start] = effects.zoom(0, plan('zoom', 0.5), whole(0), whole(1))
    expect([start.box.width / innerWidth, start.alpha]).toEqual([1.04, 0])
  })

  /** Fade, unknown ids and malformed plans are left to the DOM crossfade. */
  it('declines plans it does not draw', async () => {
    const image = await picture(20, 20, ['#f00'])
    for (const declined of [undefined, plan('fade'), plan('spin'), plan('wipe', 2), plan('zoom', 0.5, 900)]) {
      expect(await run(declined, image, image, () => {})).toBe(false)
    }
    expect(document.querySelector('canvas[aria-hidden]')).toBeNull()
  })

  /** A drawn effect ends with the overlay gone. */
  it('runs a wipe to the end', async () => {
    const image = await picture(20, 20, ['#f00'])
    document.body.append(image)
    expect(await run(plan('wipe', 0.5, 60), image, image, () => {})).toBe(true)
    expect(document.querySelector('canvas[aria-hidden]')).toBeNull()
    image.remove()
  })
})
