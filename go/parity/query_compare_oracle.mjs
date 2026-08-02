/**
 * Exercises the real comparison helpers and value parsers.
 *
 * The parsers are private, so a parsed value is observed through the filter
 * that uses it: a query is built for the written value and applied to probe
 * entries, and which of them match reveals the threshold.
 *
 * The result is written to file descriptor 3.
 */
import { writeSync } from 'node:fs'

import { compare, listCompare, cmpFilter } from '../../packages/query/dist/query/cmp-filter.js'

const chunks = []
for await (const chunk of process.stdin) chunks.push(chunk)
const request = JSON.parse(Buffer.concat(chunks).toString('utf-8'))

/** Reports which probes a query for the written value matches. */
const probeMatches = (key, written, probes, toEntry) => {
  const ast = { key, op: '=', value: { value: written } }
  let unknown = false
  cmpFilter(ast, { queryErrorHandler: () => { unknown = true } })
  if (unknown) return null
  return probes.map(probe => !!ast.filter(toEntry(probe)))
}

const durations = request.durations.map(written =>
  probeMatches('duration', written, request.durationProbes, value => ({ duration: value })),
)
const ratios = request.ratios.map(written =>
  probeMatches('ratio', written, request.ratioProbes, value => ({
    width: value[0],
    height: value[1],
  })),
)
const sizes = request.sizes.map(written =>
  probeMatches('filesize', written, request.sizeProbes, value => ({
    files: [{ size: value, filename: 'a.jpg' }],
  })),
)

const numbers = []
for (const [left, right] of request.numbers) {
  for (const op of request.numericOps) {
    numbers.push(!!compare(v => v, op, right)(left))
  }
}

const texts = []
for (const [left, right] of request.texts) {
  for (const op of request.ops) {
    texts.push(!!compare(v => v, op, right)(left))
  }
}

const lists = []
for (const entry of request.lists) {
  for (const op of request.ops) {
    const values = entry.present ? entry.values : undefined
    lists.push(!!listCompare(() => values, op, entry.right, v => v)(null))
  }
}

writeSync(3, JSON.stringify({ durations, ratios, sizes, numbers, texts, lists }))
