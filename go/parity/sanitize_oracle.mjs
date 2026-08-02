/**
 * Exercises the real query parameter sanitiser and the pagination it feeds.
 *
 * The result is written to file descriptor 3.
 */
import { writeSync } from 'node:fs'

import { sanitizeInt } from '../../packages/server/dist/api/database/sanitize.js'

const wireNumber = value => {
  if (Number.isNaN(value)) return 'NaN'
  if (value === Infinity) return 'Infinity'
  if (value === -Infinity) return '-Infinity'
  if (Object.is(value, -0)) return '-0'
  return value
}

const chunks = []
for await (const chunk of process.stdin) chunks.push(chunk)
const request = JSON.parse(Buffer.concat(chunks).toString('utf-8'))

const values = request.cases.map(testCase =>
  wireNumber(sanitizeInt(testCase.value, testCase.min, testCase.max, testCase.defaultValue)),
)

// Mirrors the offset and limit derivation of the database route.
const pages = request.pages.map(page => ({
  offset: wireNumber(sanitizeInt(page.offset, 0, page.length, 0)),
  limit: wireNumber(sanitizeInt(page.limit, Math.min(10, page.length), page.length, page.length)),
}))

writeSync(3, JSON.stringify({ values, pages }))
