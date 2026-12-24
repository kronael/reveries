import { useLayoutEffect, useRef } from 'react'
import { useAppContext } from '../AppContext'
import type { BrowseRow } from '../api/models'
import { photosPath } from '../routes'

interface CategoriesProps {
  rows: BrowseRow[]
  category: string
}

export function Categories({rows, category}: CategoriesProps) {
  const {route, go, position, locationKey, finishRestore} = useAppContext()
  const ref = useRef<HTMLElement>(null)
  const focused = useRef('')
  useLayoutEffect(() => {
    if (focused.current === locationKey) return
    const button = Array.from(ref.current!.querySelectorAll<HTMLElement>('[data-focus]'))
      .find(node => node.dataset.focus === position?.focus)
    if (button) { button.focus({preventScroll: true}); focused.current = locationKey; finishRestore() }
  }, [rows, locationKey])
  return <nav ref={ref} className="categories" data-position="categories" aria-label="Photo categories">
    {rows.filter(row => row.key !== 'users').map(row =>
      <button key={row.key} data-focus={`category:${row.key}`}
        aria-current={category === row.key ? 'page' : undefined} onClick={() => {
          const scoped = route.category && route.query
          const path = row.key === 'all' ? photosPath(route.category ? route.query : row.query)
            : row.key === 'years' && !scoped ? '/'
            : `/browse/${row.key}${scoped ? `?${new URLSearchParams({q: route.query})}` : ''}`
          go(path)
        }}>
        {row.title}
      </button>)}
  </nav>
}
