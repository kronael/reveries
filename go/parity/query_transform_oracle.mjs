/**
 * Reads the tree the real query executor builds for each query: the text of
 * the transformed tree and the tree itself, as it stands when plugins prepare
 * it.
 *
 * A request that names `auth` runs each query as a request from its user, with
 * the user filter plugin registered. The result is written to file descriptor 3.
 */
import { writeSync } from 'node:fs'

import { createContext, createExecutor, inputOf, textOf } from './query_user_filter.mjs'

const chunks = []
for await (const chunk of process.stdin) chunks.push(chunk)
const request = JSON.parse(Buffer.concat(chunks).toString('utf-8'))

const results = []
for (const query of request.queries) {
  const input = inputOf(query)
  let ast
  const executor = await createExecutor(request.auth, [{
    name: 'snapshot',
    prepareQuery: async queryAst => {
      ast = JSON.parse(JSON.stringify(queryAst))
    },
  }], request.apiServerUrl)
  const context = createContext(request.auth, input)
  try {
    await executor.execute([], textOf(input), context)
  } catch (err) {
    if (!ast) {
      results.push({ error: err.message, cause: err.cause?.message })
      continue
    }
  }
  results.push({ stringified: context.stringifiedQueryAst, ast })
}

writeSync(3, JSON.stringify({ results }))
