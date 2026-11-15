export async function picture(width: number, height: number, colors: string[]) {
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

export function pixel(x: number, y: number) {
  const canvas = document.querySelector<HTMLCanvasElement>('canvas[aria-hidden]')!
  const context = canvas.getContext('webgl')!
  const ratio = canvas.width / innerWidth
  const result = new Uint8Array(4)
  context.readPixels(Math.floor(x * ratio), canvas.height - Math.floor(y * ratio) - 1, 1, 1,
    context.RGBA, context.UNSIGNED_BYTE, result)
  return [...result]
}
