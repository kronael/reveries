import { afterEach, describe, expect, it, vi } from 'vitest'
import { animate, cancel, coverCrop, draw, FULL, OPEN, start, warm, type Box, type Paint } from './transition'
import { picture, pixel } from '../test/webgl'

const box = (x: number, y: number, width: number, height: number): Box => ({x, y, width, height})
const paint = (region: number, at: Box, crop = FULL, alpha = 1, mask = OPEN): Paint =>
  ({region, box: at, crop, alpha, mask})
const RED = [255, 0, 0, 255]
const BLUE = [0, 0, 255, 255]
const CLEAR = [0, 0, 0, 0]

afterEach(() => { cancel(); vi.restoreAllMocks() })

/** The renderer draws real photo regions with WebGL and owns no resources when idle. */
describe('photo transition renderer', () => {
  /** A region draws at the box it is given and nowhere else. */
  it('draws a region at its box', async () => {
    expect(warm()).toBe(true)
    const red = await picture(40, 20, ['#f00'])
    expect(start([red])).toBe(true)
    draw([paint(0, box(10, 10, 100, 50))])
    expect([pixel(60, 35), pixel(600, 350)]).toEqual([RED, CLEAR])
    draw([paint(0, box(500, 300, 200, 100))])
    expect([pixel(600, 350), pixel(499, 350), pixel(60, 35)]).toEqual([RED, CLEAR, CLEAR])
  })

  /** Crops select part of one image, and four atlas regions never bleed into each other. */
  it('draws crops and keeps four regions apart', async () => {
    const split = await picture(64, 32, ['#f00', '#00f'])
    const others = await Promise.all(['#0f0', '#ff0', '#0ff'].map(color => picture(30, 30, [color])))
    start([split, ...others])
    const rest = others.map((_, index) => paint(index + 1, box(100 + index * 100, 0, 80, 80)))
    draw([paint(0, box(0, 0, 80, 80), box(0, 0, 0.5, 1)), ...rest])
    expect([pixel(1, 1), pixel(40, 40)]).toEqual([RED, RED])
    draw([paint(0, box(0, 0, 80, 80), box(0.5, 0, 0.5, 1)), ...rest])
    expect([pixel(78, 78), pixel(40, 40)]).toEqual([BLUE, BLUE])
    expect([pixel(101, 1), pixel(278, 78), pixel(301, 40)])
      .toEqual([[0, 255, 0, 255], [255, 255, 0, 255], [0, 255, 255, 255]])
  })

  /** Alpha blends a region over the one below, and a mask hides one side of a line. */
  it('blends by alpha and cuts by mask', async () => {
    const red = await picture(20, 20, ['#f00'])
    const blue = await picture(20, 20, ['#00f'])
    start([red, blue])
    const whole = box(0, 0, innerWidth, innerHeight)
    draw([paint(0, whole), paint(1, whole, FULL, 0.5)])
    const [r, g, b, a] = pixel(500, 350)
    expect([Math.abs(r - 128) < 3, g, Math.abs(b - 128) < 3, a]).toEqual([true, 0, true, 255])
    draw([paint(0, whole), paint(1, whole, FULL, 1, [1, 0, 0, 0.01])])
    expect([pixel(100, 350), pixel(900, 350)]).toEqual([BLUE, RED])
  })

  /** A cover crop shows the centre of an image that is wider than its box. */
  it('computes the visible part of a covered image', () => {
    expect(coverCrop(400, 100, box(0, 0, 100, 100))).toEqual(box(0.375, 0, 0.25, 1))
    expect(coverCrop(100, 400, box(0, 0, 100, 50))).toEqual(box(0, 0.4375, 1, 0.125))
  })

  /** Every effect deletes what it created, keeps one program and context, and leaves no overlay. */
  it('releases textures, buffers and the overlay after each effect', async () => {
    const created = vi.spyOn(WebGLRenderingContext.prototype, 'createTexture')
    const deleted = vi.spyOn(WebGLRenderingContext.prototype, 'deleteTexture')
    const buffers = vi.spyOn(WebGLRenderingContext.prototype, 'createBuffer')
    const freed = vi.spyOn(WebGLRenderingContext.prototype, 'deleteBuffer')
    const programs = vi.spyOn(WebGLRenderingContext.prototype, 'createProgram')
    const contexts = vi.spyOn(HTMLCanvasElement.prototype, 'getContext')
    const red = await picture(20, 20, ['#f00'])
    const shown = vi.fn()
    for (let index = 0; index < 3; index++) {
      expect(await animate([red], 30, () => [paint(0, box(0, 0, 50, 50))], shown)).toBe('done')
    }
    expect(shown).toHaveBeenCalledTimes(3)
    expect([created.mock.calls.length, deleted.mock.calls.length]).toEqual([3, 3])
    expect([buffers.mock.calls.length, freed.mock.calls.length]).toEqual([3, 3])
    expect(programs).not.toHaveBeenCalled()
    expect(contexts.mock.calls.filter(([type]) => type === 'webgl')).toEqual([])
    expect(document.querySelector('canvas[aria-hidden]')).toBeNull()
  })

  /** A second effect cancels the first one. */
  it('cancels a running effect for the next one', async () => {
    const red = await picture(20, 20, ['#f00'])
    const frame = () => [paint(0, box(0, 0, 50, 50))]
    const first = animate([red], 5000, frame, () => {})
    const second = animate([red], 30, frame, () => {})
    expect(await first).toBe('cancelled')
    expect(await second).toBe('done')
  })

  /** A lost context ends the running effect at once and later effects fall back; it runs last because the context stays lost. */
  it('ends the effect when the context is lost', async () => {
    const red = await picture(20, 20, ['#f00'])
    const frame = () => [paint(0, box(0, 0, 50, 50))]
    const running = animate([red], 5000, frame, () => {})
    await new Promise(requestAnimationFrame)
    const canvas = document.querySelector<HTMLCanvasElement>('canvas[aria-hidden]')!
    const lose = canvas.getContext('webgl')!.getExtension('WEBGL_lose_context')!
    lose.loseContext()
    expect(await running).toBe('failed')
    expect(document.querySelector('canvas[aria-hidden]')).toBeNull()
    expect(warm()).toBe(false)
    expect(await animate([red], 30, frame, () => {})).toBe('failed')
  })
})
