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

export type TEntryProbe = {
  failure: {stage: string, error: string} | undefined
  data: unknown
}

export type TEntryOutcome =
  | {kept: true, data: unknown}
  | {kept: false, stage: string, error: string}

/**
 * Which side of the extraction split one entry falls on.
 *
 * Every probe lands on exactly one side: an entry the stage could not process
 * is a failure with a stage and a reason, never an entry passed through
 * untouched. The caller writes a kept entry and records a failed one, so kept
 * plus failed is the number of entries the stage saw.
 */
export function classifyEntry(probe: TEntryProbe, schema: TJsonSchema): TEntryOutcome {
  if (probe.failure)
    return {kept: false, ...probe.failure}

  const invalid = validateBySchema(probe.data, schema)
  if (invalid)
    return {kept: false, stage: 'validate', error: invalid}

  return {kept: true, data: probe.data}
}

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

export function createExtractorTask(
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

  const probeEntry = async (entry: TExtractorEntry): Promise<TEntryProbe> => {
    if (Date.now() >= readyUntil) {
      const health = await client.getHealth()
      if (!health.ready) {
        readyUntil = 0
        return {failure: {stage: 'ready', error: health.error || 'not ready'}, data: undefined}
      }
      readyUntil = Date.now() + READY_TTL
    }

    const suffix = previewSuffix(entry)!
    const buffer = await storage.readFile(entry, suffix)

    return client.extract(capability.name, buffer)
      .then(data => ({failure: undefined, data}))
      .catch((err: any) => {
        readyUntil = 0
        return {failure: {stage: 'extract', error: `${err.message || err}`}, data: undefined}
      })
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
      const outcome = classifyEntry(await probeEntry(entry), schema)
      if (!outcome.kept)
        return recordFailure(entry, outcome.stage, outcome.error)

      await storage.writeFile(entry, capability.entrySuffix, outcome.data)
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
