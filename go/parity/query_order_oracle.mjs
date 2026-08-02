/**
 * Exercises the real query ordering.
 *
 * The random ordering is deliberately absent: it shuffles with an unseeded
 * generator and has no value to compare.
 *
 * The result is written to file descriptor 3.
 */
import { writeSync } from 'node:fs'

import { orderByKey, orderByFn, sortBy } from '../../packages/query/dist/query/order-by.js'

const chunks = []
for await (const chunk of process.stdin) chunks.push(chunk)
const request = JSON.parse(Buffer.concat(chunks).toString('utf-8'))

const reasons = []
const ast = request.count
  ? { fn: 'count', value: request.key }
  : { value: request.key }
const context = { queryErrorHandler: (_a, _c, reason) => reasons.push(reason) }

if (request.count) {
  orderByFn(ast, context)
} else {
  orderByKey(ast, context)
}

const entries = request.entries.slice()
const ordered = ast.sort
  ? ast.sort(entries)
  : entries.sort(sortBy(ast.scoreFn, ast.direction))

writeSync(3, JSON.stringify({
  order: ordered.map(entry => entry.id),
  direction: ast.direction ?? 'asc',
  known: reasons.length === 0,
  reasons,
}))
