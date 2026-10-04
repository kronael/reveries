/**
 * Runs queries through the real query executor over the fixture entries, with
 * the server's query context. A request that names `auth` runs each query as
 * a request from its user, with the user filter plugin registered.
 *
 * The "stringifyEntry" operation renders each entry's search text instead.
 * The result is written to file descriptor 3.
 */
import { writeSync } from 'node:fs'

import { stringifyEntry } from '../../packages/query/dist/index.js'
import { createContext, createExecutor, inputOf, textOf } from './query_user_filter.mjs'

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
  const executor = await createExecutor(request.auth, [], request.apiServerUrl)
  const results = []
  for (const query of request.queries) {
    const input = inputOf(query)
    try {
      const entries = await executor.execute(
        request.entries, textOf(input), createContext(request.auth, input),
      )
      results.push({ ids: entries.map(entry => entry.id) })
    } catch (err) {
      const result = { error: err.message }
      if (err.cause) result.cause = err.cause.message
      results.push(result)
    }
  }
  writeSync(3, JSON.stringify({ results }))
}
