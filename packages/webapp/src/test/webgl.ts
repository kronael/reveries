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

export function watchOverlays() {
  const seen = {count: 0, hidden: new Set<string>(), stop: () => observer.disconnect()}
  const observer = new MutationObserver(records => {
    for (const record of records) {
      for (const node of record.addedNodes) {
        if (node instanceof HTMLCanvasElement && node.hasAttribute('aria-hidden')) seen.count++
      }
      const target = record.target as HTMLElement
      if (record.type === 'attributes' && target.style.visibility === 'hidden')
        seen.hidden.add(target.dataset.id || target.querySelector<HTMLElement>('[data-id]')?.dataset.id || '')
    }
  })
  observer.observe(document.body, {childList: true, subtree: true, attributes: true, attributeFilter: ['style']})
  return seen
}
