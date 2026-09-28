import Logger from '@home-gallery/logger'
import { TDatabaseMapper, TExtractor, TExtractorEntry, TExtractorTask, TPlugin, TPluginManager, TStorage } from '@home-gallery/types'

import { RemotePluginClient } from './client.js'
import { TRemoteCapability, TRemoteDescriptor } from './descriptor.js'
import { foldFields } from './fields.js'
import { TJsonSchema, validateBySchema } from './jsonSchema.js'
import { FailureManifest } from './manifest.js'
import { toMetaKey } from '../../extractor/storage.js'

const log = Logger('plugin.remote')

export const IMAGE_PREVIEW_PLUGIN = 'imagePreviewExtractor'

const PREVIEW_MAX_SIZE = 800
const READY_TTL = 5000

export type TCapabilitySchemas = {[capability: string]: TJsonSchema}

/**
 * Turns a fetched descriptor into an ordinary plugin.
 *
 * The result goes through the same loader, dependency resolution and extension
 * registry as a compiled plugin — a remote plugin is a second kind of plugin,
 * not a second registry.
 *
 * `servesExtraction` states whether this manager can supply preview bytes.
 * `gallery database create` loads no preview extractor, so the same descriptor
 * registers only its database hook there.
 */
export function createRemotePlugin(
  descriptor: TRemoteDescriptor,
  client: RemotePluginClient,
  schemas: TCapabilitySchemas,
  servesExtraction: boolean,
): TPlugin {
  const requires = servesExtraction
    ? [IMAGE_PREVIEW_PLUGIN, ...(descriptor.requires || [])]
    : [...(descriptor.requires || [])]

  return {
    name: descriptor.name,
    version: descriptor.version,
    requires,
    environments: ['server'],
    async initialize(manager: TPluginManager) {
      for (const capability of descriptor.capabilities) {
        if (capability.hooks.includes('extractor') && servesExtraction)
          await manager.register('extractor', createExtractor(descriptor, capability, client, schemas[capability.name], manager))
        if (capability.hooks.includes('database'))
          await manager.register('database', createDatabaseMapper(capability))
      }
    },
  }
}

function createExtractor(
  descriptor: TRemoteDescriptor,
  capability: TRemoteCapability,
  client: RemotePluginClient,
  schema: TJsonSchema,
  manager: TPluginManager,
): TExtractor {
  return {
    name: capability.name,
    phase: 'file',
    async create(storage: TStorage) {
      const config = manager.getConfig()
      const context = manager.getContext()
      const { imagePreviewSizes, sizeToImagePreviewSuffix } = context
      const previewSuffixes: string[] = (imagePreviewSizes || [])
        .filter((size: number) => size <= PREVIEW_MAX_SIZE)
        .map(sizeToImagePreviewSuffix)
      const manifest = new FailureManifest(config?.storage?.dir || '.', descriptor.name)

      return createExtractorTask(descriptor, capability, client, schema, storage, previewSuffixes, manifest)
    },
  }
}

function createExtractorTask(
  descriptor: TRemoteDescriptor,
  capability: TRemoteCapability,
  client: RemotePluginClient,
  schema: TJsonSchema,
  storage: TStorage,
  previewSuffixes: string[],
  manifest: FailureManifest,
): TExtractorTask {
  let readyUntil = 0

  const previewSuffix = (entry: TExtractorEntry) => previewSuffixes.find(suffix => storage.hasFile(entry, suffix))

  const recordFailure = async (entry: TExtractorEntry, stage: string, error: string) => {
    log.warn(`Plugin ${descriptor.name} failed ${stage} of ${capability.name} for ${entry}: ${error}`)
    await manifest.record({entry: entry.sha1sum, capability: capability.name, stage, error})
  }

  const isReady = async (entry: TExtractorEntry) => {
    if (Date.now() < readyUntil)
      return true

    const health = await client.getHealth()
    if (!health.ready) {
      readyUntil = 0
      await recordFailure(entry, 'ready', health.error || 'not ready')
      return false
    }
    readyUntil = Date.now() + READY_TTL
    return true
  }

  return {
    test(entry: TExtractorEntry) {
      if (!capability.mediaTypes.includes(entry.type))
        return false
      if (storage.hasFile(entry, capability.entrySuffix))
        return false
      return !!previewSuffix(entry)
    },
    async task(entry: TExtractorEntry) {
      if (!await isReady(entry))
        return

      const suffix = previewSuffix(entry)!
      const buffer = await storage.readFile(entry, suffix)

      const data = await client.extract(capability.name, buffer)
        .catch(async (err: any) => {
          readyUntil = 0
          await recordFailure(entry, 'extract', `${err.message || err}`)
          return undefined
        })
      if (typeof data == 'undefined')
        return

      const invalid = validateBySchema(data, schema)
      if (invalid) {
        await recordFailure(entry, 'validate', invalid)
        return
      }

      await storage.writeFile(entry, capability.entrySuffix, data)
    },
  }
}

function createDatabaseMapper(capability: TRemoteCapability): TDatabaseMapper {
  const metaKey = toMetaKey(capability.entrySuffix)

  return {
    name: capability.name,
    order: 1,
    mapEntry(entry: any, media: any) {
      const artifact = entry.meta?.[metaKey]
      if (!artifact)
        return media
      foldFields(artifact, capability.fields, media)
      return media
    },
  }
}
