import assert from 'node:assert/strict'
import test from 'node:test'

import {QueryExecutor} from '@home-gallery/plugin'

import SimilarQueryPlugin from './similarQueryPlugin.ts'

const embedding = (data, version = 'space') => ({
  schema: 1,
  model: 'siglip',
  version,
  dimensions: data.length,
  encoding: 'float32',
  data,
})

const getSimilarQuery = async () => {
  let query
  await SimilarQueryPlugin.initialize({
    register(type, extension) {
      if (type == 'query') {
        query = extension
      }
    },
  })
  return query
}

const createContext = entries => ({
  textFn: () => '',
  queryErrorHandler(_, __, reason) {
    throw new Error(reason)
  },
  plugin: {
    database: {
      entries: {
        findAll: () => entries,
        findAllByIdPrefix: id => entries.filter(entry => entry.id.startsWith(id)),
      },
    },
    similar: {seedId: 'seed'},
  },
})

test('finds visually similar entries in the same SigLIP space', async () => {
  const entries = [
    {id: 'seed', semanticEmbedding: embedding([1, 0])},
    {id: 'near', semanticEmbedding: embedding([0.8, 0.6])},
    {id: 'low', semanticEmbedding: embedding([-1, 0])},
    {id: 'wrong-space', semanticEmbedding: embedding([1, 0], 'other')},
  ]
  const executor = new QueryExecutor()
  executor.addQueryPlugins([await getSimilarQuery()])

  const result = await executor.execute(entries, '', createContext(entries))

  assert.deepEqual(result.map(entry => entry.id), ['seed', 'near'])
})

test('falls back to legacy similarity hashes', async () => {
  const entries = [
    {id: 'seed', similarityHash: '////'},
    {id: 'same', similarityHash: '////'},
  ]
  const executor = new QueryExecutor()
  executor.addQueryPlugins([await getSimilarQuery()])

  const result = await executor.execute(entries, '', createContext(entries))

  assert.deepEqual(result.map(entry => entry.id).sort(), ['same', 'seed'])
})
