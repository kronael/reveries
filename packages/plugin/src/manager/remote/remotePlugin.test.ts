import assert from 'node:assert/strict'
import fc from 'fast-check'
import fs from 'fs/promises'
import http from 'http'
import path from 'path'
import t from 'tap'

import { TPlugin } from '@home-gallery/types'

import { PluginManager } from '../manager.js'
import { validateBySchema } from './jsonSchema.js'
import { TFailureRecord } from './manifest.js'
import { createExtractorTask, IMAGE_PREVIEW_PLUGIN, TEntryProbe } from './remotePlugin.js'

type TServiceOption = {
  descriptor: any
  schema?: any
  extract?: any
}

const PREVIEW_SUFFIX = 'image-preview-800.jpg'
const SPLIT_SEED = 20260930

const extractorContext = {
  type: 'extractorContext',
  plugin: {},
  imagePreviewSizes: [800],
  sizeToImagePreviewSuffix: (size: number) => `image-preview-${size}.jpg`,
}

const previewPlugin: TPlugin = {
  name: IMAGE_PREVIEW_PLUGIN,
  version: '1.0.0',
  async initialize() {},
}

const colourSchema = {
  type: 'object',
  required: ['rgb'],
  properties: {
    rgb: {type: 'array', minItems: 3, maxItems: 3, items: {type: 'integer'}},
  },
}

const colourDescriptor = (overrides: any = {}, capability: any = {}) => ({
  name: 'dominantColour',
  version: '1.0.0',
  apiVersion: '1.0',
  capabilities: [{
    name: 'dominantColour',
    hooks: ['extractor', 'database'],
    entrySuffix: 'dominant-colour.json',
    mediaTypes: ['image'],
    fields: [{from: 'rgb', to: 'plugin.dominantColour.rgb'}],
    ...capability,
  }],
  ...overrides,
})

async function startService(option: TServiceOption) {
  const sendJson = (res: http.ServerResponse, status: number, body: any) => {
    res.writeHead(status, {'Content-Type': 'application/json'})
    res.end(JSON.stringify(body))
  }

  const server = http.createServer((req, res) => {
    const url = new URL(req.url || '/', 'http://127.0.0.1')
    if (url.pathname == '/plugin.json') {
      return sendJson(res, 200, option.descriptor)
    } else if (url.pathname == '/ready') {
      return sendJson(res, 200, {ready: 'OK'})
    } else if (url.pathname == '/extract.schema.json') {
      return sendJson(res, 200, option.schema ?? colourSchema)
    } else if (url.pathname == '/extract') {
      return sendJson(res, 200, option.extract ?? {rgb: [10, 20, 30]})
    }
    sendJson(res, 404, {error: {code: 'not_found', message: `No route ${url.pathname}`}})
  })

  await new Promise<void>(resolve => server.listen(0, '127.0.0.1', resolve))
  const { port } = server.address() as {port: number}
  return {
    url: `http://127.0.0.1:${port}`,
    close: () => new Promise<void>(resolve => server.close(() => resolve())),
  }
}

const createStorage = () => {
  const writes: {entry: string, suffix: string, data: unknown}[] = []
  return {
    writes,
    get written() {
      return Object.fromEntries(writes.map(write => [write.suffix, write.data]))
    },
    hasFile: (_: any, suffix: string) => suffix == PREVIEW_SUFFIX,
    readFile: async () => Buffer.from('not a real jpeg'),
    writeFile: async (entry: any, suffix: string, data: any) => {
      writes.push({entry: entry.sha1sum, suffix, data})
    },
  }
}

const imageEntry = () => ({sha1sum: 'abc123', type: 'image', files: [], meta: {}}) as any

t.test('remote plugin registration', async t => {
  t.test('registers a plugin service from its URL alone', async t => {
    const service = await startService({descriptor: colourDescriptor()})
    t.teardown(service.close)

    const manager = new PluginManager({pluginManager: {plugins: [{url: service.url}]}})
    await manager.loadPlugins()

    const plugin = manager.getPlugins().find(p => p.name == 'dominantColour')
    t.ok(plugin)
    t.equal(plugin?.version, '1.0.0')
    t.equal(manager.getPluginServices()[0].registered, true)
  })

  t.test('refuses a second service that reuses a plugin name', async t => {
    const first = await startService({descriptor: colourDescriptor()})
    const second = await startService({descriptor: colourDescriptor()})
    t.teardown(first.close)
    t.teardown(second.close)

    const manager = new PluginManager({
      pluginManager: {plugins: [{url: first.url}, {url: second.url}]}
    })
    await manager.loadPlugins()

    t.equal(manager.getPlugins().filter(p => p.name == 'dominantColour').length, 1)
    const failed = manager.getPluginServices().filter(s => !s.registered)
    t.equal(failed.length, 1)
    t.match(failed[0].error, /Duplicate plugin name dominantColour/)
  })

  t.test('refuses a wire version the gallery does not speak', async t => {
    const service = await startService({descriptor: colourDescriptor({apiVersion: '2.0'})})
    t.teardown(service.close)

    const manager = new PluginManager({pluginManager: {plugins: [{url: service.url}]}})
    await manager.loadPlugins()

    t.equal(manager.getPlugins().length, 0)
    t.match(manager.getPluginServices()[0].error, /speaks apiVersion 2.0/)
  })

  t.test('refuses a hook family the gallery does not own', async t => {
    const service = await startService({descriptor: colourDescriptor({}, {hooks: ['telemetry']})})
    t.teardown(service.close)

    const manager = new PluginManager({pluginManager: {plugins: [{url: service.url}]}})
    await manager.loadPlugins()

    t.equal(manager.getPlugins().length, 0)
    t.match(manager.getPluginServices()[0].error, /unknown hook telemetry/)
  })

  t.test('refuses a field target outside the plugin namespace', async t => {
    const service = await startService({
      descriptor: colourDescriptor({}, {fields: [{from: 'rgb', to: 'id'}]})
    })
    t.teardown(service.close)

    const manager = new PluginManager({pluginManager: {plugins: [{url: service.url}]}})
    await manager.loadPlugins()

    t.equal(manager.getPlugins().length, 0)
    t.match(manager.getPluginServices()[0].error, /outside the plugin namespace/)
  })

  t.test('refuses an extract schema the gallery cannot enforce', async t => {
    const service = await startService({
      descriptor: colourDescriptor(),
      schema: {type: 'object', properties: {rgb: {type: 'string', pattern: '^#'}}},
    })
    t.teardown(service.close)

    const manager = new PluginManager({pluginManager: {plugins: [{url: service.url}]}}, extractorContext)
    await manager.addPlugin(previewPlugin)
    await manager.loadPlugins()

    t.equal(manager.getPlugins().find(p => p.name == 'dominantColour'), undefined)
    t.match(manager.getPluginServices()[0].error, /unsupported keyword pattern/)
  })
})

t.test('remote plugin extraction', async t => {
  t.test('writes a response that satisfies the plugin schema', async t => {
    const service = await startService({descriptor: colourDescriptor()})
    t.teardown(service.close)

    const manager = new PluginManager({pluginManager: {plugins: [{url: service.url}]}}, extractorContext)
    await manager.addPlugin(previewPlugin)
    await manager.loadPlugins()

    const extension = manager.getExtensions()
      .find(e => e.type == 'extractor' && e.plugin.name == 'dominantColour')
    const storage = createStorage()
    const task = await extension?.extension.create(storage)

    t.equal(task.test(imageEntry()), true)
    await task.task(imageEntry())

    t.same(storage.written['dominant-colour.json'], {rgb: [10, 20, 30]})
  })

  t.test('records an invalid response in the failure manifest and writes nothing', async t => {
    const service = await startService({descriptor: colourDescriptor(), extract: {rgb: [10, 20]}})
    t.teardown(service.close)

    const dir = t.testdir()
    const manager = new PluginManager({
      storage: {dir},
      pluginManager: {plugins: [{url: service.url}]},
    }, extractorContext)
    await manager.addPlugin(previewPlugin)
    await manager.loadPlugins()

    const extension = manager.getExtensions()
      .find(e => e.type == 'extractor' && e.plugin.name == 'dominantColour')
    const storage = createStorage()
    const task = await extension?.extension.create(storage)
    await task.task(imageEntry())

    t.same(storage.written, {})
    const manifest = await fs.readFile(path.join(dir, 'dominantColour-failures.ndjson'), 'utf-8')
    const failure = JSON.parse(manifest.trim())
    t.equal(failure.entry, 'abc123')
    t.equal(failure.stage, 'validate')
    t.match(failure.error, /at least 3 required/)
  })

  t.test('records an unreachable service instead of skipping the entry', async t => {
    const service = await startService({descriptor: colourDescriptor()})
    const dir = t.testdir()
    const manager = new PluginManager({
      storage: {dir},
      pluginManager: {plugins: [{url: service.url}]},
    }, extractorContext)
    await manager.addPlugin(previewPlugin)
    await manager.loadPlugins()

    const extension = manager.getExtensions()
      .find(e => e.type == 'extractor' && e.plugin.name == 'dominantColour')
    const storage = createStorage()
    const task = await extension?.extension.create(storage)
    await service.close()

    await task.task(imageEntry())

    t.same(storage.written, {})
    const manifest = await fs.readFile(path.join(dir, 'dominantColour-failures.ndjson'), 'utf-8')
    const failure = JSON.parse(manifest.trim())
    t.equal(failure.entry, 'abc123')
    t.equal(failure.stage, 'ready')
    t.equal(manager.getPluginServices()[0].registered, true)
  })
})

t.test('remote plugin database mapping', async t => {
  t.test('folds the declared field paths onto the entry', async t => {
    const service = await startService({descriptor: colourDescriptor()})
    t.teardown(service.close)

    const manager = new PluginManager({pluginManager: {plugins: [{url: service.url}]}})
    await manager.loadPlugins()

    const extension = manager.getExtensions()
      .find(e => e.type == 'database' && e.plugin.name == 'dominantColour')
    const media: any = {id: 'abc123'}
    extension?.extension.mapEntry({meta: {dominantColour: {rgb: [10, 20, 30]}}}, media)

    t.same(media.plugin.dominantColour.rgb, [10, 20, 30])
    t.equal(media.id, 'abc123')
  })
})

const channelArb = fc.integer({min: 0, max: 255})

const answerArb = fc.oneof(
  {weight: 6, arbitrary: fc.record({rgb: fc.array(channelArb, {minLength: 3, maxLength: 3})})},
  {weight: 2, arbitrary: fc.record({rgb: fc.array(channelArb, {maxLength: 5})})},
  {weight: 1, arbitrary: fc.constant({})},
  {weight: 1, arbitrary: fc.jsonValue()},
)

const probeArb = fc.oneof(
  fc.record({
    failure: fc.record({
      stage: fc.constantFrom('ready', 'extract'),
      error: fc.string({minLength: 1, maxLength: 20}),
    }),
    data: fc.constant(undefined),
  }),
  fc.record({failure: fc.constant(undefined), data: answerArb}),
)

const sha1sumArb = fc.string({
  unit: fc.constantFrom(...'0123456789abcdef'),
  minLength: 8,
  maxLength: 8,
})

const batchArb = fc.uniqueArray(
  fc.record({sha1sum: sha1sumArb, probe: probeArb}),
  {minLength: 1, maxLength: 20, selector: entry => entry.sha1sum},
)

const createClient = () => {
  let probe: TEntryProbe = {failure: undefined, data: undefined}
  return {
    use: (next: TEntryProbe) => {
      probe = next
    },
    getHealth: async () => probe.failure?.stage == 'ready'
      ? {ready: false, error: probe.failure.error}
      : {ready: true, error: null},
    extract: async () => {
      if (probe.failure?.stage == 'extract')
        throw new Error(probe.failure.error)
      return probe.data
    },
  }
}

const createRecorder = () => {
  const failures: TFailureRecord[] = []
  return {
    failures,
    file: 'dominantColour-failures.ndjson',
    record: async (failure: TFailureRecord) => {
      failures.push(failure)
    },
  }
}

/**
 * Runs the real extraction task over one batch and reports the split it made.
 *
 * `kept` is what reached storage and `failed` is what reached the manifest —
 * the same two places the 85-entry run counted.
 */
const runBatch = async (batch: {sha1sum: string, probe: TEntryProbe}[]) => {
  const client = createClient()
  const storage = createStorage()
  const recorder = createRecorder()
  const task = createExtractorTask(
    colourDescriptor(),
    colourDescriptor().capabilities[0],
    client as any,
    colourSchema,
    storage as any,
    [PREVIEW_SUFFIX],
    recorder as any,
  )

  for (const {sha1sum, probe} of batch) {
    client.use(probe)
    await task.task({...imageEntry(), sha1sum})
  }

  return {kept: storage.writes, failed: recorder.failures}
}

t.test('remote plugin extraction split', async t => {
  t.test('the generated batches reach both sides and every failure stage', async t => {
    const stages: {[stage: string]: number} = {}
    let kept = 0
    let failed = 0
    let both = 0

    for (const batch of fc.sample(batchArb, {numRuns: 200, seed: SPLIT_SEED})) {
      const split = await runBatch(batch)
      kept += split.kept.length
      failed += split.failed.length
      if (split.kept.length && split.failed.length)
        both++
      split.failed.forEach(failure => stages[failure.stage] = (stages[failure.stage] || 0) + 1)
    }

    t.ok(kept > 0, `${kept} entries were kept`)
    t.ok(failed > 0, `${failed} entries failed`)
    t.ok(both > 100, `${both} of 200 batches split into both sides`)
    t.same(Object.keys(stages).sort(), ['extract', 'ready', 'validate'])
    Object.entries(stages).forEach(([stage, count]) => t.comment(`failed at ${stage}: ${count}`))
  })

  t.test('kept plus failed is the batch, disjoint, each entry once', async t => {
    await fc.assert(fc.asyncProperty(batchArb, async batch => {
      const {kept, failed} = await runBatch(batch)
      const keptEntries = kept.map(write => write.entry)
      const failedEntries = failed.map(failure => failure.entry)

      assert.equal(kept.length + failed.length, batch.length, 'kept plus failed is the batch total')
      assert.deepEqual(keptEntries.filter(entry => failedEntries.includes(entry)), [], 'kept and failed are disjoint')
      assert.deepEqual(
        [...keptEntries, ...failedEntries].sort(),
        batch.map(entry => entry.sha1sum).sort(),
        'every entry appears in exactly one side',
      )
    }), {numRuns: 200, seed: SPLIT_SEED})

    t.pass('200 generated batches partition into kept and failed')
  })

  t.test('a kept entry satisfies the schema and a failed one carries its reason', async t => {
    await fc.assert(fc.asyncProperty(batchArb, async batch => {
      const {kept, failed} = await runBatch(batch)

      for (const write of kept) {
        assert.equal(write.suffix, 'dominant-colour.json', 'a kept entry is written under the capability suffix')
        assert.equal(validateBySchema(write.data, colourSchema), null, 'a kept entry satisfies the schema')
      }
      for (const failure of failed) {
        assert.ok(['ready', 'extract', 'validate'].includes(failure.stage), `unknown stage ${failure.stage}`)
        assert.ok(failure.error.length > 0, 'a failed entry carries a reason')
      }
    }), {numRuns: 200, seed: SPLIT_SEED})

    t.pass('no entry lands on the wrong side of the split')
  })
})
