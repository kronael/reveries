import { useLayoutEffect, useState, type RefObject } from 'react'

export function useClientRect(ref: RefObject<HTMLElement | null>) {
  const [rect, setRect] = useState<DOMRect | null>(null)
  useLayoutEffect(() => {
    const element = ref.current
    if (!element) return
    const update = () => {
      const next = element.getBoundingClientRect()
      setRect(previous => previous && previous.width === next.width && previous.height === next.height &&
        previous.x === next.x && previous.y === next.y ? previous : next)
    }
    update()
    const observer = new ResizeObserver(update)
    observer.observe(element)
    return () => observer.disconnect()
  }, [ref])
  return rect
}
