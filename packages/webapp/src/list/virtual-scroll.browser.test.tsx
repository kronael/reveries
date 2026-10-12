import { render } from '@testing-library/react'
import { describe, expect, it } from 'vitest'
import { page } from 'vitest/browser'

import { VirtualScroll } from './VirtualScroll'

describe('virtual scroll', () => {
  it.fails('RV162: renders more rows after the window gets taller', async () => {
    await page.viewport(800, 300)
    const items = Array.from({length: 200}, () => ({height: 100, top: 0}))
    const {container} = render(
      <VirtualScroll items={items} padding={0}>{({index}) => <span>row {index}</span>}</VirtualScroll>,
    )
    await new Promise(r => setTimeout(r, 200))
    const before = container.querySelectorAll('.item').length
    await page.viewport(800, 1600)
    await new Promise(r => setTimeout(r, 500))
    const after = container.querySelectorAll('.item').length
    expect(after, `rows before the resize: ${before}, innerHeight now ${window.innerHeight}`).toBeGreaterThanOrEqual(16)
  })
})
