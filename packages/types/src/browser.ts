import type { TPluginManager } from "./plugin.js"
import type { TQueryContext } from "./query.js"

export type * from './config.js'
export type * from './entry.js'
export type * from './logger.js'
export type * from './manager.js'
export type * from './plugin.js'
export type * from './query.js'

export type TBrowserPlugin = {
  name: string
  version: string
  requires?: string[]
  initialize: (manager: TPluginManager) => Promise<void>
}

export type TBrowserPluginManager = TPluginManager & {
  loadPlugins(): Promise<void>
  executeQuery(entries: any, query: string, context: TQueryContext): Promise<any>
}
