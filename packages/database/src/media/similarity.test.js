import t from 'tap'

import { similarityMapper } from './similarity.js'

t.test('persists signed versioned SigLIP vectors', t => {
  const data = [-0.5, 0.25, 0.75]
  const media = {}
  similarityMapper.mapEntry({
    meta: {
      semanticEmbeddings: {
        model: 'siglip',
        version: 'siglip-base-patch16-256',
        data,
      }
    }
  }, media)

  t.same(media.semanticEmbedding, {
    schema: 1,
    model: 'siglip',
    version: 'siglip-base-patch16-256',
    dimensions: 3,
    encoding: 'float32',
    data,
  })
  t.notOk(media.similarityHash)
  t.end()
})

t.test('retains similarityHash for legacy MobileNet vectors', t => {
  const media = {}
  similarityMapper.mapEntry({
    meta: {
      similarityEmbeddings: {
        model: 'mobilenet',
        version: 'v2',
        data: [0.1, 0.2, 0.3, 0.4],
      }
    }
  }, media)

  t.type(media.similarityHash, 'string')
  t.notOk(media.semanticEmbedding)
  t.end()
})

t.test('retains MobileNet vectors written to semantic metadata', t => {
  const media = {}
  similarityMapper.mapEntry({
    meta: {
      semanticEmbeddings: {
        model: 'mobilenet',
        version: 'v2',
        data: [0.1, 0.2, 0.3, 0.4],
      }
    }
  }, media)

  t.type(media.similarityHash, 'string')
  t.notOk(media.semanticEmbedding)
  t.end()
})
