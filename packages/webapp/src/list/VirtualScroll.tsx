import { useLayoutEffect, useRef, useState, type ReactNode } from 'react'

type Row = {top: number, height: number, columns: {item: {id: string}, index: number, members?: {id: string}[]}[]}

const rowOf = <T extends Row>(items: T[], id: string) => items.find(row => row.columns.some(cell =>
  cell.item.id === id || cell.members?.some(item => item.id === id)))

function visible(items: Row[], top: number, height: number) {
  const start = Math.max(0, items.findIndex(row => row.top + row.height >= top))
  let end = start
  while (end < items.length && items[end].top < top + height) end++
  return {start, end}
}

export function VirtualScroll<T extends Row>({
  items, children, onVisible, onScroll, onSize, initial = {id: '', delta: 0}, pending = false,
  jump = {id: '', count: 0},
}: {
  items: T[], children: (row: T) => ReactNode,
  onVisible: (first: number, last: number) => void, onScroll?: () => void, onSize?: (width: number, height: number) => void,
  initial?: {id: string, delta: number}, pending?: boolean, jump?: {id: string, count: number},
}) {
  const ref = useRef<HTMLDivElement>(null)
  const anchor = useRef({...initial, foot: ''})
  const previous = useRef<T[]>([])
  const [view, setView] = useState({top: 0, height: window.innerHeight})
  const {start, end} = visible(items, view.top, view.height)
  const last = items.at(-1)
  const lastId = last?.columns.at(-1)!.item.id
  const callbacks = useRef({onVisible, onSize})
  callbacks.current = {onVisible, onSize}

  useLayoutEffect(() => {
    const element = ref.current!
    const report = () => {
      const style = getComputedStyle(element)
      callbacks.current.onSize?.(element.clientWidth - parseFloat(style.paddingLeft) - parseFloat(style.paddingRight),
        element.clientHeight)
    }
    report()
    if (document.activeElement === document.body) (element.firstElementChild as HTMLElement).focus({preventScroll: true})
    const observer = new ResizeObserver(report)
    observer.observe(element)
    return () => observer.disconnect()
  }, [])

  useLayoutEffect(() => {
    const element = ref.current!
    const update = () => {
      const row = items.find(row => row.top + row.height >= element.scrollTop)
      // Photos that load before the last ones do not push the foot away.
      const foot = element.scrollTop && element.scrollTop + element.clientHeight > element.scrollHeight - 2 ? lastId! : ''
      if (row && !pending) anchor.current = {id: row.columns[0].item.id, delta: element.scrollTop - row.top, foot}
      setView({top: element.scrollTop, height: element.clientHeight})
    }
    if (previous.current !== items || !pending) {
      const row = rowOf(items, anchor.current.id)
      const before = items[0]?.columns[0].item.id !== previous.current[0]?.columns[0].item.id
      element.scrollTop = before && lastId === anchor.current.foot ? element.scrollHeight : row ? row.top + anchor.current.delta : 0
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
  }, [items, pending])

  useLayoutEffect(() => {
    const row = rowOf(items, jump.id)
    if (row) ref.current!.scrollTop = row === last ? ref.current!.scrollHeight : row.top
    if (row) anchor.current = {id: jump.id, delta: 0, foot: ''}
  }, [jump])

  useLayoutEffect(() => {
    const element = ref.current!
    const {start, end} = visible(items, element.scrollTop, element.clientHeight)
    if (items.length && !pending) callbacks.current.onVisible(items[start].columns[0].index,
      items[Math.min(end, items.length - 1)].columns.at(-1)!.index)
  }, [items, view, pending])

  return <div ref={ref} className="stream-scroll" data-position="photos" onScroll={onScroll} aria-label="Photo stream">
    <div tabIndex={-1} style={{position: 'relative', height: last ? last.top + last.height : 0}}>
      {items.slice(Math.max(0, start - 2), end + 3).map(row =>
        <div key={row.columns[0].item.id} style={{position: 'absolute', top: row.top,
          height: row.height, width: '100%'}}>{children(row)}</div>)}
    </div>
  </div>
}
