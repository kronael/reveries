/**
 * Drives the real query text cache plugin and replays a scripted sequence of
 * lookups and events.
 *
 * The result is written to file descriptor 3.
 */
import { writeSync } from 'node:fs'

import queryTextCache from '../../packages/server/dist/api/database/queryTextCache.js'

function createManager(contextType) {
  const logs = []
  const handlers = {}
  const registered = []

  const manager = {
    createLogger: () => ({
      trace: message => logs.push({ level: 'trace', msg: message }),
      debug: message => logs.push({ level: 'debug', msg: message }),
    }),
    getContext: () => ({
      type: contextType,
      eventbus: {
        on(channel, handler) {
          handlers[channel] = handler
        },
      },
    }),
    register: async (type, plugin) => registered.push({ type, plugin }),
  }
  return { manager, logs, handlers, registered }
}

async function runScenario(request) {
  const { manager, logs, handlers, registered } = createManager(request.contextType)
  await queryTextCache.initialize(manager)

  if (!registered.length) {
    return { registered: false, texts: [], calls: 0, logs, cached: 0 }
  }

  const plugin = registered[0].plugin
  const entries = request.entries.map(id => ({ id }))

  let calls = 0
  const context = {
    textFn: entry => {
      calls++
      return `text:${entry.id}:${calls}`
    },
  }
  plugin.transformRules[0].transform({ type: 'query' }, context)

  const texts = []
  for (const step of request.steps) {
    switch (step.kind) {
      case 'text':
        texts.push(context.textFn(entries[step.entry]))
        break
      case 'serverEvent':
        handlers.server?.({ action: step.action })
        break
      case 'databaseEvent':
        handlers.database?.({
          action: step.action,
          entries: (step.entries ?? []).map(index => entries[index]),
        })
        break
      default:
        throw new Error(`unknown step ${step.kind}`)
    }
  }

  return { registered: true, texts, calls, logs }
}

async function run(request) {
  switch (request.operation) {
    case 'batch': {
      const results = []
      for (const nested of request.requests) results.push(await run(nested))
      return { results }
    }
    case 'queryTextCache':
      return runScenario(request)
    default:
      throw new Error(`unknown query cache operation ${request.operation}`)
  }
}

const chunks = []
for await (const chunk of process.stdin) chunks.push(chunk)
const result = await run(JSON.parse(Buffer.concat(chunks).toString('utf-8')))
writeSync(3, JSON.stringify(result))
