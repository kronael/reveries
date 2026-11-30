export interface Box { x: number, y: number, width: number, height: number }

export interface Paint { region: number, box: Box, crop: Box, alpha: number, mask: number[] }

const SIZE = 1024
const GUTTER = 2
const VERTEX = 'attribute vec4 a;varying vec2 v,p;void main(){v=a.zw;p=a.xy;gl_Position=vec4(a.xy,0.,1.);}'
const FRAGMENT = 'precision mediump float;uniform sampler2D t;uniform float a;uniform vec4 m;varying vec2 v,p;' +
  'void main(){gl_FragColor=texture2D(t,v)*a*clamp((m.z-dot(p,m.xy))/m.w,0.,1.);}'

let canvas: HTMLCanvasElement | null = null
let gl: WebGLRenderingContext | null = null
let program: WebGLProgram | null = null
let isBroken = false
let current: {regions: Box[], texture: WebGLTexture, buffer: WebGLBuffer,
  frame: number, resolve: (outcome: Outcome) => void} | null = null

export type Outcome = 'done' | 'cancelled' | 'failed'

export const FULL: Box = {x: 0, y: 0, width: 1, height: 1}
export const OPEN = [0, 0, 1, 1]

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
    canvas.addEventListener('webglcontextlost', event => { event.preventDefault(); cancel('failed'); program = null })
    canvas.addEventListener('webglcontextrestored', () => { isBroken = false; program = null })
    gl = canvas.getContext('webgl', {antialias: false, depth: false, stencil: false, preserveDrawingBuffer: false})
  }
  if (!gl || gl.isContextLost() || isBroken) return false
  program ??= link(gl)
  isBroken = !program
  return !isBroken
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

export function start(images: HTMLImageElement[]) {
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
  context.enable(context.BLEND)
  context.blendFunc(context.ONE, context.ONE_MINUS_SRC_ALPHA)
  current = {...upload(context, images), buffer, frame: 0, resolve: () => {}}
  return true
}

export function draw(paints: Paint[]) {
  const context = gl!
  const corners = [[0, 0], [1, 0], [0, 1], [0, 1], [1, 0], [1, 1]]
  context.clearColor(0, 0, 0, 0)
  context.clear(context.COLOR_BUFFER_BIT)
  for (const {region: index, box, crop, alpha, mask} of paints) {
    const region = current!.regions[index]
    const vertices = corners.flatMap(([x, y]) => [(box.x + x * box.width) / innerWidth * 2 - 1,
      1 - (box.y + y * box.height) / innerHeight * 2,
      region.x + (crop.x + x * crop.width) * region.width, region.y + (crop.y + y * crop.height) * region.height])
    context.uniform1f(context.getUniformLocation(program!, 'a'), alpha)
    context.uniform4fv(context.getUniformLocation(program!, 'm'), mask)
    context.bufferData(context.ARRAY_BUFFER, new Float32Array(vertices), context.DYNAMIC_DRAW)
    context.drawArrays(context.TRIANGLES, 0, 6)
  }
}

export function cancel(outcome: Outcome = 'cancelled') {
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
  resolve(outcome)
}

export function animate(images: HTMLImageElement[], duration: number, frame: (t: number) => Paint[],
  shown: () => void) {
  cancel()
  if (!start(images)) return Promise.resolve<Outcome>('failed')
  const effect = current!
  return new Promise<Outcome>(resolve => {
    let begin = 0
    const step = (now: number) => {
      begin ||= now
      const t = Math.min(1, (now - begin) / duration)
      draw(frame(t))
      if (begin === now) shown()
      if (t < 1) effect.frame = requestAnimationFrame(step)
      else { effect.resolve = () => resolve('done'); cancel() }
    }
    effect.resolve = resolve
    effect.frame = requestAnimationFrame(step)
  })
}

export function isMotionAllowed(reduceMotion: boolean) {
  return !reduceMotion && !matchMedia('(prefers-reduced-motion: reduce)').matches
}

export function endpoint(image: HTMLImageElement, width: number, height: number) {
  const rect = image.getBoundingClientRect()
  if (getComputedStyle(image).objectFit !== 'contain') return {box: rect, crop: coverCrop(width, height, rect)}
  const scale = Math.min(rect.width / width, rect.height / height)
  return {box: {x: rect.x + (rect.width - width * scale) / 2, y: rect.y + (rect.height - height * scale) / 2,
    width: width * scale, height: height * scale}, crop: FULL}
}
