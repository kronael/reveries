import type { Item } from '../api/models'

const longestGap = 4 * 60 * 60 * 1000

export function sameMoment(items: Item[], selected: ReadonlySet<string>) {
  const next = new Set(selected)
  const dated = items.map(item => ({id: item.id, time: Date.parse(item.date)}))
    .filter(row => !Number.isNaN(row.time)).sort((left, right) => left.time - right.time)
  for (const rows of [dated, dated.slice().reverse()])
    rows.forEach((row, index) => {
      const last = rows[index - 1]
      if (last && next.has(last.id) && Math.abs(row.time - last.time) <= longestGap) next.add(row.id)
    })
  return next
}
