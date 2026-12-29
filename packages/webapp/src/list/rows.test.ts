import { expect, it } from 'vitest'
import type { Item } from '../api/models'
import { rowsOf } from './rows'

const lastRow = (count: number) => {
  const items = Array.from({length: count}, () => ({width: 1500, height: 1000}) as Item)
  return rowsOf(items, {width: 1002, padding: 2, minHeight: 100, maxHeight: 250, maxPortraitHeight: 320}).at(-1)!
}
const width = (row: ReturnType<typeof lastRow>) => row.columns.reduce((sum, cell) => sum + cell.width, 0)

it('fills the width with a last row that is nearly full', () => {
  const row = rowsOf([{width: 1900, height: 1000}, {width: 1600, height: 1000}] as Item[],
    {width: 1002, padding: 2, minHeight: 100, maxHeight: 250, maxPortraitHeight: 320})[0]
  expect([row.height, width(row)]).toEqual([286, 1000])
})

it('keeps the height of a last row that is far from full', () => {
  const row = lastRow(4)
  expect([row.columns.length, row.height, width(row)]).toEqual([1, 250, 375])
})
