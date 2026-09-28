import { TPlugin } from '@home-gallery/types'

import { RemotePluginClient } from './remote/client.js'
import { TRemoteDescriptor } from './remote/descriptor.js'

export type TPluginContext = {
  plugin: TPlugin
  /**
   * Plugin file. Null if plugin was added by source
   */
  file: string | null
  /**
   * Public plugin Dir. Null if plugin is a single file
   */
  publicDir: string | null
  /**
   * Plugin service. Null if the plugin is not a remote one
   */
  service: TPluginService | null
  initialized: boolean
}

/**
 * One configured plugin URL and what came back from it.
 *
 * A failed registration keeps its entry so a plugin that never registered
 * stays visible instead of vanishing from the gallery's view of itself.
 */
export type TPluginService = {
  url: string
  client: RemotePluginClient
  descriptor: TRemoteDescriptor | null
  registered: boolean
  error: string | null
}
