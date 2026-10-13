import { useLayoutEffect, useRef, useState, type ReactNode } from 'react'

type Row = {top: number, height: number, columns: {item: {id: string}, index: number}[]}

export function VirtualScroll<T extends Row>({items, children, onVisible, onScroll, lastId = ''}: {
  items: T[], children: (row: T) => ReactNode,
  onVisible: (first: number, last: number) => void, onScroll?: () => void, lastId?: string,
}) {
  const ref = useRef<HTMLDivElement>(null)
  const anchor = useRef({id: lastId, delta: 0})
  const previous = useRef<T[]>([])
  const [view, setView] = useState({top: 0, height: window.innerHeight})
  const start = Math.max(0, items.findIndex(row => row.top + row.height >= view.top))
  let end = start
  while (end < items.length && items[end].top < view.top + view.height) end++

  useLayoutEffect(() => {
    const element = ref.current!
    const update = () => {
      const row = items.find(row => row.top + row.height >= element.scrollTop)
      if (row) anchor.current = {id: row.columns[0].item.id, delta: element.scrollTop - row.top}
      setView({top: element.scrollTop, height: element.clientHeight})
    }
    if (previous.current !== items) {
      const row = items.find(row => row.columns.some(cell => cell.item.id === anchor.current.id))
      element.scrollTop = row ? Math.max(0, row.top + anchor.current.delta) : 0
      previous.current = items
    }
    update()
    const observer = new ResizeObserver(update)
    observer.observe(element)
    element.addEventListener('scroll', update)
    return () => {
      observer.disconnect()
      element.removeEventListener('scroll', update)
    }
  }, [items])

  useLayoutEffect(() => {
    if (items.length) onVisible(items[start].columns[0].index,
      items[Math.min(end, items.length - 1)].columns.at(-1)!.index)
  }, [start, end, items, view.height])

  const last = items.at(-1)
  return <div ref={ref} className="stream-scroll" onScroll={onScroll} aria-label="Photo stream">
    <div style={{position: 'relative', height: last ? last.top + last.height : 0}}>
      {items.slice(Math.max(0, start - 2), end + 3).map(row =>
        <div key={row.columns[0].item.id} style={{position: 'absolute', top: row.top,
          height: row.height, width: '100%'}}>{children(row)}</div>)}
    </div>
  </div>
}
