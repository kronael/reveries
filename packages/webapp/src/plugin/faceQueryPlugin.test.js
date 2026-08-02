import assert from 'node:assert/strict'
import test from 'node:test'

import {QueryExecutor} from '@home-gallery/plugin'

import FaceQueryPlugin from './faceQueryPlugin.ts'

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
    face: {id: 'reference.0'},
  },
})

const getFaceQuery = async () => {
  let query
  await FaceQueryPlugin.initialize({
    register(type, extension) {
      if (type == 'query') {
        query = extension
      }
    },
  })
  return query
}

test('excludes descriptors from a different model space', async () => {
  const referenceFace = {
    descriptor: [0, 0],
    descriptorModel: 'opencv/sface@revision',
  }
  const entries = [
    {id: 'reference', faces: [referenceFace]},
    {id: 'same-space', faces: [{...referenceFace, descriptor: [0.1, 0.1]}]},
    {id: 'wrong-space', faces: [{descriptor: [0, 0], descriptorModel: 'face-api'}]},
    {id: 'legacy', faces: [{descriptor: [0, 0]}]},
  ]
  const executor = new QueryExecutor()
  executor.addQueryPlugins([await getFaceQuery()])

  const result = await executor.execute(entries, '', createContext(entries))

  assert.deepEqual(result.map(entry => entry.id), ['reference', 'same-space'])
})
