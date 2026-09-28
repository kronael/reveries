import fs from 'fs/promises'
import http from 'http'
import path from 'path'
import t from 'tap'

import { TPlugin } from '@home-gallery/types'

import { PluginManager } from '../manager.js'
import { IMAGE_PREVIEW_PLUGIN } from './remotePlugin.js'

type TServiceOption = {
  descriptor: any
  schema?: any
  extract?: any
}

const PREVIEW_SUFFIX = 'image-preview-800.jpg'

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
  const written: {[suffix: string]: any} = {}
  return {
    written,
    hasFile: (_: any, suffix: string) => suffix == PREVIEW_SUFFIX,
    readFile: async () => Buffer.from('not a real jpeg'),
    writeFile: async (_: any, suffix: string, data: any) => {
      written[suffix] = data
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
