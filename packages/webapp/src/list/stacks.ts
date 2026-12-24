import type { Item } from '../api/models'

export interface Stack {item: Item, members: Item[], end: number}

const rank = (item: Item) => item.play + (item.burst ? 3 : 0)

/** One stack per tile: a burst shares one, led by its best photo, until its members are open. */
export function stackItems(items: Item[], open: ReadonlySet<string>) {
  const stacks: Stack[] = []
  items.forEach((item, end) => {
    const last = stacks.at(-1)
    if (!last || !item.burst || open.has(item.id)) return stacks.push({item, members: [item], end})
    last.members.push(item)
    last.end = end
    if (rank(item) > rank(last.item)) last.item = item
  })
  return stacks
}
