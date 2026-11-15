import { afterEach, describe, expect, it, vi } from 'vitest'
import { animate, cancel, coverCrop, draw, FULL, start, warm, type Box, type Cell } from './transition'

async function picture(width: number, height: number, colors: string[]) {
  const source = Object.assign(document.createElement('canvas'), {width, height})
  const context = source.getContext('2d')!
  colors.forEach((color, index) => {
    context.fillStyle = color
    context.fillRect(index * width / colors.length, 0, width / colors.length, height)
  })
  const image = new Image()
  image.src = source.toDataURL()
  await image.decode()
  return image
}

function pixel(x: number, y: number) {
  const canvas = document.querySelector<HTMLCanvasElement>('canvas[aria-hidden]')!
  const context = canvas.getContext('webgl')!
  const ratio = canvas.width / innerWidth
  const result = new Uint8Array(4)
  context.readPixels(Math.floor(x * ratio), canvas.height - Math.floor(y * ratio) - 1, 1, 1,
    context.RGBA, context.UNSIGNED_BYTE, result)
  return [...result]
}

const box = (x: number, y: number, width: number, height: number): Box => ({x, y, width, height})
const cell = (image: HTMLImageElement, from: Box, to: Box): Cell =>
  ({image, from, to, fromCrop: FULL, toCrop: FULL})
const RED = [255, 0, 0, 255]
const BLUE = [0, 0, 255, 255]
const CLEAR = [0, 0, 0, 0]

afterEach(() => { cancel(); vi.restoreAllMocks() })

/** The renderer draws real photo cells with WebGL and owns no resources when idle. */
describe('photo transition renderer', () => {
  /** A cell moves from its source to its destination rectangle. */
  it('draws a cell at the start, middle and end of its move', async () => {
    expect(warm()).toBe(true)
    const red = await picture(40, 20, ['#f00'])
    expect(start([cell(red, box(10, 10, 100, 50), box(500, 300, 200, 100))])).toBe(true)
    draw(0)
    expect(pixel(60, 35)).toEqual(RED)
    expect(pixel(600, 350)).toEqual(CLEAR)
    draw(0.5)
    expect(pixel(330, 200)).toEqual(RED)
    expect(pixel(60, 35)).toEqual(CLEAR)
    draw(1)
    expect(pixel(600, 350)).toEqual(RED)
    expect(pixel(499, 350)).toEqual(CLEAR)
  })

  /** Crops interpolate inside one image, and four atlas regions never bleed into each other. */
  it('moves between crops and keeps four cells apart', async () => {
    const split = await picture(64, 32, ['#f00', '#00f'])
    const others = await Promise.all(['#0f0', '#ff0', '#0ff'].map(color => picture(30, 30, [color])))
    const cells = [{image: split, from: box(0, 0, 80, 80), to: box(0, 0, 80, 80),
      fromCrop: box(0, 0, 0.5, 1), toCrop: box(0.5, 0, 0.5, 1)},
    ...others.map((image, index) => cell(image, box(100 + index * 100, 0, 80, 80), box(100 + index * 100, 0, 80, 80)))]
    start(cells)
    draw(0)
    expect([pixel(1, 1), pixel(40, 40)]).toEqual([RED, RED])
    draw(1)
    expect([pixel(78, 78), pixel(40, 40)]).toEqual([BLUE, BLUE])
    expect([pixel(101, 1), pixel(278, 78), pixel(301, 40)])
      .toEqual([[0, 255, 0, 255], [255, 255, 0, 255], [0, 255, 255, 255]])
  })

  /** A cover crop shows the centre of an image that is wider than its box. */
  it('computes the visible part of a covered image', () => {
    expect(coverCrop(400, 100, box(0, 0, 100, 100))).toEqual(box(0.375, 0, 0.25, 1))
    expect(coverCrop(100, 400, box(0, 0, 100, 50))).toEqual(box(0, 0.4375, 1, 0.125))
  })

  /** Every effect deletes what it created, keeps one program and leaves no overlay. */
  it('releases textures, buffers and the overlay after each effect', async () => {
    const created = vi.spyOn(WebGLRenderingContext.prototype, 'createTexture')
    const deleted = vi.spyOn(WebGLRenderingContext.prototype, 'deleteTexture')
    const buffers = vi.spyOn(WebGLRenderingContext.prototype, 'createBuffer')
    const freed = vi.spyOn(WebGLRenderingContext.prototype, 'deleteBuffer')
    const programs = vi.spyOn(WebGLRenderingContext.prototype, 'createProgram')
    const red = await picture(20, 20, ['#f00'])
    const shown = vi.fn()
    for (let index = 0; index < 3; index++) {
      expect(await animate([cell(red, box(0, 0, 50, 50), box(100, 100, 50, 50))], 30, shown)).toBe(true)
    }
    expect(shown).toHaveBeenCalledTimes(3)
    expect([created.mock.calls.length, deleted.mock.calls.length]).toEqual([3, 3])
    expect([buffers.mock.calls.length, freed.mock.calls.length]).toEqual([3, 3])
    expect(programs).not.toHaveBeenCalled()
    expect(document.querySelector('canvas[aria-hidden]')).toBeNull()
  })

  /** A second effect cancels the first one. */
  it('cancels a running effect for the next one', async () => {
    const red = await picture(20, 20, ['#f00'])
    const first = animate([cell(red, box(0, 0, 50, 50), box(100, 100, 50, 50))], 5000, () => {})
    const second = animate([cell(red, box(0, 0, 50, 50), box(100, 100, 50, 50))], 30, () => {})
    expect(await first).toBe(false)
    expect(await second).toBe(true)
  })

  /** A lost context ends the running effect at once and later effects fall back; it runs last because the context stays lost. */
  it('ends the effect when the context is lost', async () => {
    const red = await picture(20, 20, ['#f00'])
    const running = animate([cell(red, box(0, 0, 50, 50), box(100, 100, 50, 50))], 5000, () => {})
    await new Promise(requestAnimationFrame)
    const canvas = document.querySelector<HTMLCanvasElement>('canvas[aria-hidden]')!
    const lose = canvas.getContext('webgl')!.getExtension('WEBGL_lose_context')!
    lose.loseContext()
    expect(await running).toBe(false)
    expect(document.querySelector('canvas[aria-hidden]')).toBeNull()
    expect(warm()).toBe(false)
    expect(await animate([cell(red, box(0, 0, 50, 50), box(100, 100, 50, 50))], 30, () => {})).toBe(false)
  })
})
