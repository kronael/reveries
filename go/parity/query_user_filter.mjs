/**
 * Shared by the query oracles: the plugins the TypeScript server registers (the
 * semantic plugin always, the user filter when users are named), and the
 * request a query runs with once the request names users.
 */
import { QueryExecutor } from '../../packages/plugin/dist/query/queryExecutor.js'
import { SemanticQueryPlugin } from '../../packages/plugin/dist/query/semanticQueryPlugin.js'
import userFilterPlugin from '../../packages/server/dist/auth/userFilter.js'
import { createQueryContext } from '../../packages/server/dist/api/database/queryContext.js'

const silent = { trace() {}, debug() {}, info() {}, warn() {}, error() {} }

/**
 * A query executor with the semantic plugin, which embeds its terms through the
 * inference service at `apiServerUrl`, and with the user filter plugin when
 * `auth` names users.
 */
export async function createExecutor(auth, extraPlugins = [], apiServerUrl = '') {
  const executor = new QueryExecutor()
  const registered = []
  await SemanticQueryPlugin.initialize({
    getConfig: () => ({ extractor: { apiServer: { url: apiServerUrl } } }),
    getContext: () => ({ type: 'serverContext' }),
    register: (_type, plugin) => registered.push(plugin),
  })
  if (auth) {
    await userFilterPlugin.initialize({
      createLogger: () => silent,
      getConfig: () => ({
        server: { auth: { users: auth.users, public: { filter: auth.publicFilter } } },
      }),
      getContext: () => ({ type: 'serverContext' }),
      register: (_type, plugin) => registered.push(plugin),
    })
  }
  executor.addQueryPlugins([...registered, ...extraPlugins])
  return executor
}

/** A query is a string, `{text, user}` or `{values}` for a repeated q. */
export const inputOf = query => (typeof query == 'string' ? { text: query } : query)

/** The text the executor receives; a repeated q reaches it as an array. */
export const textOf = input => input.values ?? input.text

/** The server's query context, for a request from the input's user. */
export function createContext(auth, input) {
  const req = auth
    ? { method: 'GET', headers: {}, socket: { remoteAddress: '127.0.0.1' }, username: input.user }
    : {}
  return createQueryContext({ config: {} }, req)
}
