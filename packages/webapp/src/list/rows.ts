import type { Item } from '../api/models'

export interface RowOptions {
  width: number
  padding: number
  minHeight: number
  maxHeight: number
  maxPortraitHeight: number
}

const sum = (numbers: number[]) => numbers.reduce((total, number) => total + number, 0)

// rowsOf lays photos out in rows of one height each that fill the width.
export function rowsOf(items: Item[], {width, padding, minHeight, maxHeight, maxPortraitHeight}: RowOptions) {
  const rows: {top: number, height: number, columns: {item: Item, index: number, width: number, height: number}[]}[] = []
  let ratios: number[] = []
  let first = 0
  let top = 0
  const targetHeight = () => sum(ratios) / ratios.length < 1 ? maxPortraitHeight : maxHeight
  const space = () => width - (ratios.length - 1) * padding
  // close ends the row; without a width to fill, its cells keep their shape.
  const close = (height: number, fill?: number) => {
    const columns = ratios.map((ratio, offset) =>
      ({item: items[first + offset], index: first + offset, width: Math.round(height * ratio), height}))
    if (fill !== undefined) {
      const scale = fill / sum(columns.map(cell => cell.width))
      for (const cell of columns) cell.width = Math.round(cell.width * scale)
    }
    rows.push({top, height, columns})
    top += height + padding
    first += ratios.length
    ratios = []
  }
  for (let index = 0; index < items.length; index++) {
    const {width: itemWidth, height: itemHeight} = items[index]
    ratios.push(itemWidth > 0 && itemHeight > 0 ? itemWidth / itemHeight : 1)
    const target = targetHeight()
    const natural = sum(ratios) * target
    if (natural < space()) continue
    const shrunk = Math.round(target * (space() / natural))
    if (shrunk >= minHeight) close(shrunk, space())
    else if (ratios.length > 1 && sum(ratios.slice(0, -1)) < natural / minHeight) {
      // the row without this photo is nearer to its height than the row at the minimum
      ratios.pop()
      index--
      close(targetHeight(), space())
    } else close(minHeight, space())
  }
  const full = Math.round(space() / sum(ratios)) // a last row that is nearly full fills the width too
  if (full <= targetHeight() * 1.25) close(full, space())
  else if (ratios.length) close(targetHeight())
  return rows
}
