/**
 * Drives the real query executor composition.
 *
 * The executor rebuilds its transform rules from the built in list, so the
 * built in count is read from a fresh executor and the plugin contribution is
 * compared against the fixture's own base rules.
 *
 * The result is written to file descriptor 3.
 */
import { writeSync } from 'node:fs'

import { QueryExecutor } from '../../packages/plugin/dist/query/queryExecutor.js'

const chunks = []
for await (const chunk of process.stdin) chunks.push(chunk)
const request = JSON.parse(Buffer.concat(chunks).toString('utf-8'))

const builtInCount = new QueryExecutor().transformRules.length

const executor = new QueryExecutor()
executor.addQueryPlugins(
  request.queryPlugins.map(plugin => {
    const entry = { name: plugin.name }
    if (plugin.order) entry.order = plugin.order
    if (plugin.textValue) entry.textFn = () => plugin.textValue
    if (plugin.prepare) entry.prepareQuery = async ast => ast
    if (plugin.handler) entry.queryHandler = () => plugin.handlerResult
    if (plugin.transformRules?.length) entry.transformRules = plugin.transformRules
    return entry
  }),
)

const contributed = executor.transformRules.slice(builtInCount)
const composed =
  request.baseText + ' ' + executor.textFns.map(textFn => textFn({})).join(' ')
const handled = !![...executor.queryHandlers, () => request.contextHandler].find(handler =>
  handler({}, {}, 'reason'),
)

writeSync(3, JSON.stringify({
  order: executor.plugins.map(plugin => plugin.name),
  rules: [...request.baseRules, ...contributed],
  text: composed,
  preparers: executor.plugins.filter(plugin => plugin.prepareQuery).map(plugin => plugin.name),
  handled,
}))
