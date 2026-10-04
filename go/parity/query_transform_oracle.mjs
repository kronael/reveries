/**
 * Reads the tree the real query executor builds for each query: the text of
 * the transformed tree and the tree itself, as it stands when plugins prepare
 * it.
 *
 * The result is written to file descriptor 3.
 */
import { writeSync } from 'node:fs'

import { QueryExecutor } from '../../packages/plugin/dist/query/queryExecutor.js'
import { createQueryContext } from '../../packages/server/dist/api/database/queryContext.js'

const chunks = []
for await (const chunk of process.stdin) chunks.push(chunk)
const request = JSON.parse(Buffer.concat(chunks).toString('utf-8'))

const results = []
for (const text of request.queries) {
  let ast
  const executor = new QueryExecutor()
  executor.addQueryPlugins([{
    name: 'snapshot',
    prepareQuery: async queryAst => {
      ast = JSON.parse(JSON.stringify(queryAst))
    },
  }])
  const context = createQueryContext({ config: {} }, {})
  try {
    await executor.execute([], text, context)
  } catch (err) {
    if (!ast) {
      results.push({ error: err.message, cause: err.cause?.message })
      continue
    }
  }
  results.push({ stringified: context.stringifiedQueryAst, ast })
}

writeSync(3, JSON.stringify({ results }))
