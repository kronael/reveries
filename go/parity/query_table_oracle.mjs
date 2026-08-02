/**
 * Drives the real comparison table across keys, operators and values.
 *
 * The result is written to file descriptor 3.
 */
import { writeSync } from 'node:fs'

import { cmpFilter } from '../../packages/query/dist/query/cmp-filter.js'

const chunks = []
for await (const chunk of process.stdin) chunks.push(chunk)
const request = JSON.parse(Buffer.concat(chunks).toString('utf-8'))

const matches = []
const supported = []

for (const testCase of request.cases) {
  const ast = { key: testCase.key, op: testCase.op, value: { value: testCase.value } }
  let unknown = false
  cmpFilter(ast, { queryErrorHandler: () => { unknown = true } })
  supported.push(!unknown)

  for (const entry of request.entries) {
    matches.push(!!ast.filter(entry))
  }
}

writeSync(3, JSON.stringify({ matches, supported }))
