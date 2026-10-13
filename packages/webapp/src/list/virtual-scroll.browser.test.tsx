/** Viewport resizing and prepending keep virtual rows visible and anchored. */
import { render, waitFor } from '@testing-library/react'
import { describe, expect, it } from 'vitest'
import { VirtualScroll } from './VirtualScroll'

const rows = (start = 0) => Array.from({length: 100}, (_, index) => ({
  top: index * 100, height: 100, columns: [{item: {id: String(start + index)}, index}],
}))

describe('virtual scroll', () => {
  it('RV162: renders more rows when the scroll viewport gets taller', async () => {
    const view = (height: number) => <div style={{height}}><VirtualScroll items={items}
      onVisible={() => {}}>{row => <span>row {row.columns[0].item.id}</span>}</VirtualScroll></div>
    const items = rows()
    const {container, rerender} = render(view(300))
    const before = container.querySelectorAll('span').length
    rerender(view(1600))
    await waitFor(() => expect(container.querySelectorAll('span').length).toBeGreaterThan(before + 10))
  })

  it('keeps the visible photo in place after rows prepend', async () => {
    const view = (items: ReturnType<typeof rows>) => <div style={{height: 300}}>
      <VirtualScroll items={items} onVisible={() => {}}>{row => <span>row {row.columns[0].item.id}</span>}</VirtualScroll>
    </div>
    const {container, rerender} = render(view(rows(100)))
    const scroll = container.querySelector('.stream-scroll')!
    scroll.scrollTop = 225
    scroll.dispatchEvent(new Event('scroll'))
    await waitFor(() => expect(container.textContent).toContain('row 102'))
    rerender(view([...rows(0), ...rows(100).map(row => ({...row, top: row.top + 10000}))]))
    await waitFor(() => expect(scroll.scrollTop).toBe(10225))
  })
})
