import assert from 'node:assert/strict'
import test from 'node:test'

import {QueryExecutor} from '@home-gallery/plugin'

import SemanticQueryPlugin from './semanticQueryPlugin.ts'

const createEntry = (id, data, version = 'test-space') => ({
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

const createContext = () => ({
  textFn: () => '',
  queryErrorHandler(_, __, reason) {
    throw new Error(reason)
  },
  plugin: {},
})

const getSemanticQuery = async () => {
  let query
  const manager = {
    register(type, extension) {
      if (type == 'query') {
        query = extension
      }
    },
  }
  await SemanticQueryPlugin.initialize(manager)
  if (!query) {
    throw new Error('semantic query plugin was not registered')
  }
  return query
}

test('uses the gallery prefix and ranks compatible SigLIP vectors', async t => {
  Object.defineProperty(globalThis, 'document', {
    configurable: true,
    value: {baseURI: 'http://gallery.test/photos/'},
  })
  t.after(() => Reflect.deleteProperty(globalThis, 'document'))
  const urls = []
  const originalFetch = globalThis.fetch
  globalThis.fetch = async input => {
    urls.push(`${input}`)
    return new Response(JSON.stringify({
      model: 'siglip',
      version: 'test-space',
      data: [1, 0],
    }), {
      status: 200,
      headers: {'content-type': 'application/json'},
    })
  }
  t.after(() => {
    globalThis.fetch = originalFetch
  })

  const executor = new QueryExecutor()
  executor.addQueryPlugins([await getSemanticQuery()])
  const result = await executor.execute(
    [
      createEntry('low', [-1, 0]),
      createEntry('near', [0.8, 0.6]),
      createEntry('best', [1, 0]),
      createEntry('wrong-space', [1, 0], 'other-space'),
    ],
    'red fox',
    createContext(),
  )

  assert.deepEqual(result.map(entry => entry.id), ['best', 'near'])
  assert.deepEqual(urls, ['http://gallery.test/photos/text-embed'])
})

test('surfaces ML API failures', async t => {
  const originalFetch = globalThis.fetch
  globalThis.fetch = async () => new Response(JSON.stringify({
    error: {code: 'inference_failed', message: 'Model inference failed'},
  }), {
    status: 500,
    headers: {'content-type': 'application/json'},
  })
  t.after(() => {
    globalThis.fetch = originalFetch
  })

  const executor = new QueryExecutor()
  executor.addQueryPlugins([await getSemanticQuery()])
  const error = await executor
    .execute([createEntry('1', [1, 0])], 'broken model', createContext())
    .catch(error => error)
  assert.equal(error.message, 'Failed to prepare query')
  assert.equal(
    error.cause.message,
    'Semantic search failed: Model inference failed',
  )
})

test('combines free text semantically while preserving field filters', async t => {
  const originalFetch = globalThis.fetch
  globalThis.fetch = async () => new Response(JSON.stringify({
    model: 'siglip',
    version: 'test-space',
    data: [1, 0],
  }), {
    status: 200,
    headers: {'content-type': 'application/json'},
  })
  t.after(() => {
    globalThis.fetch = originalFetch
  })

  const executor = new QueryExecutor()
  executor.addQueryPlugins([await getSemanticQuery()])
  const trip = createEntry('trip', [1, 0])
  trip.tags = ['trip']
  const other = createEntry('other', [1, 0])
  other.tags = ['other']

  const result = await executor.execute(
    [trip, other],
    'blue lake tag:trip',
    createContext(),
  )

  assert.deepEqual(result.map(entry => entry.id), ['trip'])
})
