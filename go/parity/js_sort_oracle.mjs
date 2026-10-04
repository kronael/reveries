/**
 * Sorts index arrays with the real Array.prototype.sort.
 *
 * Each case is a list of [key, date] pairs, a direction and a comparator. The
 * "tie" comparator never reports equal, as the query ordering's does. The
 * "arbitrary" one is a fixed function of the two indices that is not an
 * ordering at all, so the permutation is whatever V8's TimSort makes of it.
 *
 * The result is written to file descriptor 3.
 */
import { writeSync } from 'node:fs'

const chunks = []
for await (const chunk of process.stdin) chunks.push(chunk)
const request = JSON.parse(Buffer.concat(chunks).toString('utf-8'))

const comparator = ({ items, direction, comparator }) => (left, right) => {
  const [leftKey, leftDate] = items[left]
  const [rightKey, rightDate] = items[right]
  if (comparator == 'arbitrary') {
    return ((left * 2654435761 + right * 40503) % 7) - 3
  }
  if (comparator == 'consistent') {
    return leftKey != rightKey ? leftKey - rightKey : leftDate - rightDate
  }
  if (leftKey == rightKey) {
    return leftDate <= rightDate ? direction : -direction
  }
  return leftKey < rightKey ? direction : -direction
}

const permutations = request.cases.map(testCase => {
  const order = testCase.items.map((_, index) => index)
  return order.sort(comparator(testCase))
})

writeSync(3, JSON.stringify({ permutations }))
