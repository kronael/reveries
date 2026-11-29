import { afterEach, describe, expect, it, vi } from 'vitest'
import type { Transition } from '../api/models'
import { cancel, draw, FULL, OPEN, start, type Paint } from '../graphics/transition'
import { picture, pixel } from '../test/webgl'
import { drift, effects, run } from './effects'

const RED = [255, 0, 0, 255]
const BLUE = [0, 0, 255, 255]
const plan = (id: string, amount = 0.5, ms = 300): Transition => ({from: 'a', id, ms, seed: 1, amount, direction: 1})
const whole = (region: number): Paint =>
  ({region, box: {x: 0, y: 0, width: innerWidth, height: innerHeight}, crop: FULL, alpha: 1, mask: OPEN})

afterEach(() => { cancel(); vi.restoreAllMocks() })

/** The slideshow effects draw both photos on the shared surface and end on the incoming photo. */
describe('slideshow effects', () => {
  /** A wipe reveals the incoming photo from one corner along a soft diagonal. */
  it('wipes from the lower left to the upper right', async () => {
    start([await picture(20, 20, ['#f00']), await picture(20, 20, ['#00f'])])
    const frame = (t: number) => draw(effects.wipe(t, plan('wipe'), whole(0), whole(1)))
    frame(0)
    expect([pixel(100, 650), pixel(900, 50)]).toEqual([RED, RED])
    frame(0.5)
    expect(pixel(100, 650)).toEqual(BLUE)
    expect(pixel(900, 50)).toEqual([128, 0, 0, 128])
    frame(1)
    expect([pixel(100, 650), pixel(900, 50), pixel(500, 350)]).toEqual([BLUE, BLUE, BLUE])
  })

  /** An aperture opens at the centre or the edges without stretching the photo or retaining letterboxes. */
  it('reveals an aperture in both directions with exact aspect ratios', async () => {
    start([await picture(100, 100, ['#f00']), await picture(100, 100, ['#00f', '#0f0'])])
    const from = whole(0)
    const to = {...whole(1), box: {x: 200, y: 50, width: 600, height: 600}}
    for (const direction of [1, -1]) {
      const frame = (t: number) => draw(effects.aperture(t, {...plan('aperture'), direction}, from, to))
      frame(0)
      expect([pixel(100, 350), pixel(400, 350), pixel(600, 350)]).toEqual([RED, RED, RED])
      frame(0.5)
      expect(pixel(400, 350)).toEqual(direction === 1 ? BLUE : RED)
      expect(pixel(600, 350)).toEqual(direction === 1 ? [0, 255, 0, 255] : RED)
      expect(pixel(100, 350)).toEqual(direction === 1 ? RED : [0, 0, 0, 0])
      frame(1)
      expect([pixel(100, 350), pixel(400, 350), pixel(600, 350), pixel(500, 25)])
        .toEqual([[0, 0, 0, 0], BLUE, [0, 255, 0, 255], [0, 0, 0, 0]])
    }
  })

  /** The dip dims both photographs at its midpoint without a flash or a blank frame. */
  it('dissolves through a dim midpoint and clears outgoing letterboxes', async () => {
    start([await picture(20, 20, ['#f00']), await picture(20, 20, ['#00f'])])
    const to = {...whole(1), box: {x: 300, y: 0, width: 400, height: innerHeight}}
    const frame = (t: number) => draw(effects.dip(t, plan('dip'), whole(0), to))
    frame(0)
    expect(pixel(500, 350)).toEqual(RED)
    frame(0.5)
    const [r, g, b, a] = pixel(500, 350)
    expect(r).toBeCloseTo(48, -1)
    expect(g).toBe(0)
    expect(b).toBeCloseTo(64, -1)
    expect(a).toBeGreaterThan(0)
    frame(1)
    expect([pixel(500, 350), pixel(100, 350)]).toEqual([BLUE, [0, 0, 0, 0]])
  })

  /** Dwell motion remains inside the photo's original bounds and runs without a JavaScript frame loop. */
  it('drifts towards the server direction without cropping', async () => {
    const image = await picture(400, 200, ['#f00'])
    document.body.append(image)
    const original = image.getBoundingClientRect()
    const raf = vi.spyOn(window, 'requestAnimationFrame')
    for (const direction of [1, -1]) {
      const animation = drift(image, {...plan('fade'), direction}, 10000)!
      animation.pause()
      animation.currentTime = 10000
      const rect = image.getBoundingClientRect()
      expect(rect.width).toBeCloseTo(original.width * 0.975)
      expect(rect.left).toBeGreaterThanOrEqual(original.left)
      expect(rect.right).toBeLessThanOrEqual(original.right)
      expect(rect.top).toBeGreaterThanOrEqual(original.top)
      expect(rect.bottom).toBeLessThanOrEqual(original.bottom)
      animation.cancel()
    }
    expect(raf).not.toHaveBeenCalled()
    expect(drift(image, undefined, 10000)).toBeNull()
    image.remove()
  })

  /** A zoom grows the outgoing photo at most eight percent and settles the incoming one exactly. */
  it('dissolves within the zoom bounds', () => {
    const [from, to] = effects.zoom(1, plan('zoom', 1), whole(0), whole(1))
    expect(from.box.width / innerWidth).toBeCloseTo(1.08)
    expect([to.box.width, to.alpha]).toEqual([innerWidth, 1])
    const [, start] = effects.zoom(0, plan('zoom', 0.5), whole(0), whole(1))
    expect([start.box.width / innerWidth, start.alpha]).toEqual([1.04, 0])
  })

  /** Fade, unknown ids and malformed plans fade the outgoing photo in the DOM. */
  it('declines plans it does not draw', async () => {
    const image = await picture(20, 20, ['#f00'])
    for (const declined of [undefined, plan('fade'), plan('constructor'), plan('spin'), plan('wipe', 2),
      {...plan('aperture'), direction: 0}, plan('zoom', 0.5, 900)]) {
      expect(await run(declined, image, image)).toBe('done')
    }
    expect(document.querySelector('canvas[aria-hidden]')).toBeNull()
  })

  /** A drawn effect ends with the overlay gone. */
  it('runs a wipe to the end', async () => {
    const image = await picture(20, 20, ['#f00'])
    document.body.append(image)
    expect(await run(plan('wipe', 0.5, 60), image, image)).toBe('done')
    expect(document.querySelector('canvas[aria-hidden]')).toBeNull()
    image.remove()
  })

  /** WebGL failure uses a 200 ms DOM crossfade, irrespective of the selected effect duration. */
  it('crossfades for 200 ms when WebGL is unavailable', async () => {
    vi.spyOn(WebGLRenderingContext.prototype, 'isContextLost').mockReturnValue(true)
    const image = await picture(20, 20, ['#f00'])
    const animate = vi.spyOn(image, 'animate')
    expect(await run(plan('aperture', 1, 600), image, image)).toBe('done')
    expect(animate.mock.calls[0][1]).toBe(200)
    expect(document.querySelector('canvas[aria-hidden]')).toBeNull()
  })

  /** Context loss restores DOM pixels and crossfades; a restored context serves the next effect. */
  it('recovers from context loss without replaying the interrupted effect', async () => {
    const image = await picture(20, 20, ['#f00'])
    const running = run(plan('dip', 1, 600), image, image)
    await new Promise(requestAnimationFrame)
    const canvas = document.querySelector<HTMLCanvasElement>('canvas[aria-hidden]')!
    const extension = canvas.getContext('webgl')!.getExtension('WEBGL_lose_context')!
    const animate = vi.spyOn(image, 'animate')
    extension.loseContext()
    expect(await running).toBe('done')
    expect(image.style.visibility).toBe('')
    expect(animate.mock.calls[0][1]).toBe(200)
    const restored = new Promise(resolve => canvas.addEventListener('webglcontextrestored', resolve, {once: true}))
    extension.restoreContext()
    await restored
    expect(await run(plan('aperture', 1, 60), image, image)).toBe('done')
    expect(animate).toHaveBeenCalledTimes(1)
    expect(document.querySelector('canvas[aria-hidden]')).toBeNull()
  })
})
