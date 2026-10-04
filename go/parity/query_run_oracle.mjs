/**
 * Runs queries through the real query executor over the fixture entries, with
 * the server's query context and no plugins.
 *
 * The "stringifyEntry" operation renders each entry's search text instead.
 * The result is written to file descriptor 3.
 */
import { writeSync } from 'node:fs'

import { QueryExecutor } from '../../packages/plugin/dist/query/queryExecutor.js'
import { stringifyEntry } from '../../packages/query/dist/index.js'
import { createQueryContext } from '../../packages/server/dist/api/database/queryContext.js'

const chunks = []
for await (const chunk of process.stdin) chunks.push(chunk)
const request = JSON.parse(Buffer.concat(chunks).toString('utf-8'))

if (request.operation == 'stringifyEntry') {
  const results = request.entries.map(entry => {
    try {
      return { stringified: stringifyEntry(entry) }
    } catch {
      return { throws: true }
    }
  })
  writeSync(3, JSON.stringify({ results }))
} else {
  const executor = new QueryExecutor()
  const results = []
  for (const text of request.queries) {
    try {
      const entries = await executor.execute(request.entries, text, createQueryContext({ config: {} }, {}))
      results.push({ ids: entries.map(entry => entry.id) })
    } catch (err) {
      const result = { error: err.message }
      if (err.cause) result.cause = err.cause.message
      results.push(result)
    }
  }
  writeSync(3, JSON.stringify({ results }))
}
