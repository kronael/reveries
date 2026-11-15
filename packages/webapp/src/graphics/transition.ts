export interface Box { x: number, y: number, width: number, height: number }

export interface Cell { image: HTMLImageElement, from: Box, via?: Box, to: Box, fromCrop: Box, toCrop: Box }

const SIZE = 1024
const GUTTER = 2
const VERTEX = 'attribute vec4 a;varying vec2 v;void main(){v=a.zw;gl_Position=vec4(a.xy,0.,1.);}'
const FRAGMENT = 'precision mediump float;uniform sampler2D t;varying vec2 v;void main(){gl_FragColor=texture2D(t,v);}'

let canvas: HTMLCanvasElement | null = null
let gl: WebGLRenderingContext | null = null
let program: WebGLProgram | null = null
let current: {cells: Cell[], regions: Box[], texture: WebGLTexture, buffer: WebGLBuffer,
  frame: number, resolve: (done: boolean) => void} | null = null

export const FULL: Box = {x: 0, y: 0, width: 1, height: 1}

export function coverCrop(width: number, height: number, box: Box): Box {
  const scale = Math.max(box.width / width, box.height / height)
  const visible = {width: box.width / scale / width, height: box.height / scale / height}
  return {x: (1 - visible.width) / 2, y: (1 - visible.height) / 2, ...visible}
}

function link(context: WebGLRenderingContext) {
  const result = context.createProgram()
  for (const [type, source] of [[context.VERTEX_SHADER, VERTEX], [context.FRAGMENT_SHADER, FRAGMENT]] as const) {
    const shader = context.createShader(type)!
    context.shaderSource(shader, source)
    context.compileShader(shader)
    context.attachShader(result, shader)
    context.deleteShader(shader)
  }
  context.linkProgram(result)
  return context.getProgramParameter(result, context.LINK_STATUS) ? result : null
}

export function warm() {
  if (!canvas) {
    canvas = Object.assign(document.createElement('canvas'), {width: 1, height: 1})
    canvas.setAttribute('aria-hidden', 'true')
    canvas.style.cssText = 'position:fixed;inset:0;width:100vw;height:100vh;pointer-events:none;z-index:50'
    canvas.addEventListener('webglcontextlost', event => { event.preventDefault(); cancel(); program = null })
    canvas.addEventListener('webglcontextrestored', () => { program = gl && link(gl) })
    gl = canvas.getContext('webgl', {antialias: false, depth: false, stencil: false, preserveDrawingBuffer: false})
  }
  if (!gl || gl.isContextLost()) return false
  program ??= link(gl)
  return program != null
}

function upload(context: WebGLRenderingContext, images: HTMLImageElement[]) {
  const staging = Object.assign(document.createElement('canvas'), {width: SIZE, height: SIZE})
  const columns = images.length > 2 ? 2 : 1
  const rows = images.length > 1 ? 2 : 1
  const regions = images.map((image, index) => {
    const scale = Math.min(1, (SIZE / columns - 2 * GUTTER) / image.naturalWidth,
      (SIZE / rows - 2 * GUTTER) / image.naturalHeight)
    const box = {x: index % columns * SIZE / columns + GUTTER, y: Math.floor(index / columns) * SIZE / rows + GUTTER,
      width: image.naturalWidth * scale, height: image.naturalHeight * scale}
    staging.getContext('2d')!.drawImage(image, box.x, box.y, box.width, box.height)
    return {x: (box.x + 0.5) / SIZE, y: (box.y + 0.5) / SIZE, width: (box.width - 1) / SIZE, height: (box.height - 1) / SIZE}
  })
  const texture = context.createTexture()
  context.bindTexture(context.TEXTURE_2D, texture)
  context.texImage2D(context.TEXTURE_2D, 0, context.RGBA, context.RGBA, context.UNSIGNED_BYTE, staging)
  for (const parameter of [context.TEXTURE_WRAP_S, context.TEXTURE_WRAP_T]) {
    context.texParameteri(context.TEXTURE_2D, parameter, context.CLAMP_TO_EDGE)
  }
  context.texParameteri(context.TEXTURE_2D, context.TEXTURE_MIN_FILTER, context.LINEAR)
  staging.width = staging.height = 1
  return {texture, regions}
}

export function start(cells: Cell[]) {
  if (!warm()) return false
  const ratio = Math.min(1.5, devicePixelRatio, Math.sqrt(2_000_000 / (innerWidth * innerHeight)))
  canvas!.width = Math.round(innerWidth * ratio)
  canvas!.height = Math.round(innerHeight * ratio)
  document.body.append(canvas!)
  const context = gl!
  context.viewport(0, 0, canvas!.width, canvas!.height)
  context.useProgram(program)
  const buffer = context.createBuffer()
  context.bindBuffer(context.ARRAY_BUFFER, buffer)
  context.enableVertexAttribArray(0)
  context.vertexAttribPointer(0, 4, context.FLOAT, false, 0, 0)
  current = {cells, ...upload(context, cells.map(cell => cell.image)), buffer, frame: 0, resolve: () => {}}
  return true
}

const mix = (from: Box, to: Box, t: number): Box => ({x: from.x + (to.x - from.x) * t,
  y: from.y + (to.y - from.y) * t, width: from.width + (to.width - from.width) * t,
  height: from.height + (to.height - from.height) * t})

const ease = (t: number) => 1 - (1 - t) ** 3

function place(cell: Cell, t: number): [Box, Box] {
  if (!cell.via) return [mix(cell.from, cell.to, ease(t)), mix(cell.fromCrop, cell.toCrop, ease(t))]
  if (t < 0.2) return [mix(cell.from, cell.via, t / 0.2), cell.fromCrop]
  const settle = ease((t - 0.2) / 0.8)
  return [mix(cell.via, cell.to, settle), mix(cell.fromCrop, cell.toCrop, settle)]
}

export function draw(t: number) {
  const context = gl!
  const corners = [[0, 0], [1, 0], [0, 1], [0, 1], [1, 0], [1, 1]]
  const vertices = current!.cells.flatMap((cell, index) => {
    const [box, crop] = place(cell, t)
    const region = current!.regions[index]
    return corners.flatMap(([x, y]) => [(box.x + x * box.width) / innerWidth * 2 - 1,
      1 - (box.y + y * box.height) / innerHeight * 2,
      region.x + (crop.x + x * crop.width) * region.width, region.y + (crop.y + y * crop.height) * region.height])
  })
  context.clearColor(0, 0, 0, 0)
  context.clear(context.COLOR_BUFFER_BIT)
  context.bufferData(context.ARRAY_BUFFER, new Float32Array(vertices), context.DYNAMIC_DRAW)
  context.drawArrays(context.TRIANGLES, 0, vertices.length / 4)
}

export function cancel() {
  if (!current) return
  cancelAnimationFrame(current.frame)
  if (!gl!.isContextLost()) {
    gl!.deleteTexture(current.texture)
    gl!.deleteBuffer(current.buffer)
  }
  canvas!.width = canvas!.height = 1
  canvas!.remove()
  const {resolve} = current
  current = null
  resolve(false)
}

export function animate(cells: Cell[], duration: number, shown: () => void) {
  cancel()
  if (!start(cells)) return Promise.resolve(false)
  const effect = current!
  return new Promise<boolean>(resolve => {
    let begin = 0
    const step = (now: number) => {
      begin ||= now
      const t = Math.min(1, (now - begin) / duration)
      draw(t)
      if (begin === now) shown()
      if (t < 1) effect.frame = requestAnimationFrame(step)
      else { effect.resolve = () => resolve(true); cancel() }
    }
    effect.resolve = resolve
    effect.frame = requestAnimationFrame(step)
  })
}
