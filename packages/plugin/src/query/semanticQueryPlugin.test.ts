import t from 'tap'

import { TGalleryConfig, TGalleryContext, TLogger, TPluginManager, TQueryPlugin } from '@home-gallery/types/browser'

import { QueryExecutor } from './queryExecutor.js'
import { SemanticQueryPlugin } from './semanticQueryPlugin.js'
import { createQueryContext } from './query-test-utils.js'

const noop = () => {}

const ids = (entries: {id: string}[]) => entries.map(entry => entry.id)

const testLogger: TLogger = {error: noop, warn: noop, info: noop, debug: noop, trace: noop}

const createEntry = (id: string, data: number[], version = 'test-space') => ({
  id,
  semanticEmbedding: {
    schema: 1,
    model: 'siglip',
    version,
    dimensions: data.length,
    encoding: 'float32',
    data,
  },
})

const getSemanticQuery = async (type: TGalleryContext['type'], config: TGalleryConfig = {}) => {
  const extensions: TQueryPlugin[] = []
  const manager: TPluginManager = {
    getApiVersion: () => '0.10',
    getConfig: () => config,
    createLogger: () => testLogger,
    getContext: () => ({type, plugin: {}}),
    async register(type, extension) {
      if (type == 'query') {
        extensions.push(extension)
      }
    },
  }

  await SemanticQueryPlugin.initialize(manager)

  const [query] = extensions
  if (!query) {
    throw new Error('semantic query plugin was not registered')
  }
  return query
}

const mockTextEmbed = (t: {teardown: (fn: () => void) => void}, body: unknown, status = 200) => {
  const urls: string[] = []
  const originalFetch = globalThis.fetch
  globalThis.fetch = async (input: RequestInfo | URL) => {
    urls.push(`${input}`)
    return new Response(JSON.stringify(body), {
      status,
      headers: {'content-type': 'application/json'},
    })
  }
  t.teardown(() => {
    globalThis.fetch = originalFetch
  })
  return urls
}

const mockBaseUri = (t: {teardown: (fn: () => void) => void}, baseURI: string) => {
  Object.defineProperty(globalThis, 'document', {configurable: true, value: {baseURI}})
  t.teardown(() => Reflect.deleteProperty(globalThis, 'document'))
}

const textEmbedBody = {model: 'siglip', version: 'test-space', data: [1, 0]}

t.test('SemanticQueryPlugin', async t => {
  t.test('uses the gallery prefix and ranks compatible SigLIP vectors', async t => {
    mockBaseUri(t, 'http://gallery.test/photos/')
    const urls = mockTextEmbed(t, textEmbedBody)
    const executor = new QueryExecutor()
    executor.addQueryPlugins([await getSemanticQuery('browserContext')])

    const result = await executor.execute(
      [
        createEntry('low', [-1, 0]),
        createEntry('near', [0.8, 0.6]),
        createEntry('best', [1, 0]),
        createEntry('wrong-space', [1, 0], 'other-space'),
      ],
      'red fox',
      createQueryContext(),
    )

    t.same(ids(result), ['best', 'near'])
    t.same(urls, ['http://gallery.test/photos/text-embed'])
  })

  t.test('surfaces ML API failures', async t => {
    mockBaseUri(t, 'http://gallery.test/')
    mockTextEmbed(t, {error: {code: 'inference_failed', message: 'Model inference failed'}}, 500)
    const executor = new QueryExecutor()
    executor.addQueryPlugins([await getSemanticQuery('browserContext')])

    const error = await executor
      .execute([createEntry('1', [1, 0])], 'broken model', createQueryContext())
      .catch(error => error)

    t.same(error.message, 'Failed to prepare query')
    t.same(error.cause.message, 'Semantic search failed: Model inference failed')
  })

  t.test('combines free text semantically while preserving field filters', async t => {
    mockBaseUri(t, 'http://gallery.test/')
    mockTextEmbed(t, textEmbedBody)
    const executor = new QueryExecutor()
    executor.addQueryPlugins([await getSemanticQuery('browserContext')])
    const trip = {...createEntry('trip', [1, 0]), tags: ['trip']}
    const other = {...createEntry('other', [1, 0]), tags: ['other']}

    const result = await executor.execute([trip, other], 'blue lake tag:trip', createQueryContext())

    t.same(ids(result), ['trip'])
  })

  t.test('ranks a semantic term through the configured ML API on the server', async t => {
    const urls = mockTextEmbed(t, textEmbedBody)
    const config = {extractor: {apiServer: {url: 'http://ml.test/'}}}
    const executor = new QueryExecutor()
    executor.addQueryPlugins([await getSemanticQuery('serverContext', config)])

    const result = await executor.execute(
      [
        createEntry('low', [-1, 0]),
        createEntry('near', [0.8, 0.6]),
        createEntry('best', [1, 0]),
      ],
      'semantic:fox',
      createQueryContext(),
    )

    t.same(ids(result), ['best', 'near'])
    t.same(urls, ['http://ml.test/text-embed'])
  })

  t.test('leaves server free text to the text match', async t => {
    const urls = mockTextEmbed(t, textEmbedBody)
    const config = {extractor: {apiServer: {url: 'http://ml.test'}}}
    const executor = new QueryExecutor()
    executor.addQueryPlugins([await getSemanticQuery('serverContext', config)])

    const result = await executor.execute(
      [createEntry('fox', [1, 0]), createEntry('badger', [1, 0])],
      'fox',
      createQueryContext(),
    )

    t.same(ids(result), ['fox'])
    t.same(urls, [])
  })

  t.test('fails a semantic term without a configured ML API', async t => {
    const executor = new QueryExecutor()
    executor.addQueryPlugins([await getSemanticQuery('serverContext')])

    const error = await executor
      .execute([createEntry('1', [1, 0])], 'semantic:fox', createQueryContext())
      .catch(error => error)

    t.same(error.cause.message, 'Semantic search failed: ML API is not configured')
  })

  t.test('RV123: fails a query when an entry stores another embedding space', async t => {
    const todo = 'RV123: scoreEntry skips an entry from another embedding space while the Go server fails the query'
    mockBaseUri(t, 'http://gallery.test/')
    mockTextEmbed(t, textEmbedBody)
    const executor = new QueryExecutor()
    executor.addQueryPlugins([await getSemanticQuery('browserContext')])

    const error = await executor
      .execute([createEntry('a', [1, 0], 'other-space')], 'red fox', createQueryContext())
      .catch(error => error)

    t.ok(error instanceof Error, 'the query rejects like the server does', {todo})
    t.match(String(error?.cause?.message ?? error?.message), /stores embedding/, 'the reason names the embedding space', {todo})
  })
})
