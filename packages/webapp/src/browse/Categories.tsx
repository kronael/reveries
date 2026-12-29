import { useLayoutEffect, useRef } from 'react'
import { useAppContext } from '../AppContext'
import type { BrowseRow } from '../api/models'

interface CategoriesProps {
  rows: BrowseRow[]
  category: string
}

export function Categories({rows, category}: CategoriesProps) {
  const {go, position, locationKey, finishRestore} = useAppContext()
  const ref = useRef<HTMLElement>(null)
  const focused = useRef('')
  useLayoutEffect(() => {
    if (focused.current === locationKey) return
    const button = Array.from(ref.current!.querySelectorAll<HTMLElement>('[data-focus]'))
      .find(node => node.dataset.focus === position?.focus)
    if (button) { button.focus({preventScroll: true}); focused.current = locationKey; finishRestore() }
  }, [rows, locationKey])
  return <nav ref={ref} className="categories" data-position="categories" aria-label="Photo categories">
    {rows.map(row =>
      <button key={row.key} data-focus={`category:${row.key}`}
        aria-current={category === row.key ? 'page' : undefined} onClick={() => go(`/browse/${row.key}`)}>
        {row.title}
      </button>)}
  </nav>
}
