import type { Item } from '../api/models'

export interface Stack {item: Item, members: Item[], end: number}

const rank = (item: Item) => item.play + (item.burst ? 3 : 0)

export function stackItems(items: Item[], open: ReadonlySet<string> | 'all') {
  const stacks: Stack[] = []
  items.forEach((item, end) => {
    const last = stacks.at(-1)
    if (!last || !item.burst || open === 'all' || open.has(item.id)) {
      stacks.push({item, members: [item], end})
      return
    }
    last.members.push(item)
    last.end = end
    if (rank(item) > rank(last.item)) last.item = item
  })
  return stacks
}
