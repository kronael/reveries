import t from 'tap'

import { faceMapper } from './faces.js'

const face = {
  alignedRect: {
    box: {x: 10, y: 20, width: 30, height: 40},
    score: 0.9,
  },
  age: 30,
  gender: 'unknown',
  genderProbability: 0,
  expressions: {neutral: 1},
  descriptor: [0.1, 0.2],
}

t.test('persists the versioned face descriptor model', t => {
  const media = {}
  faceMapper.mapEntry({
    meta: {
      faces: {
        width: 100,
        height: 100,
        descriptorModel: 'opencv/sface@revision',
        data: [face],
      }
    }
  }, media)

  t.equal(media.faces[0].descriptorModel, 'opencv/sface@revision')
  t.end()
})

t.test('labels old descriptors as face-api', t => {
  const media = {}
  faceMapper.mapEntry({
    meta: {
      faces: {
        width: 100,
        height: 100,
        data: [face],
      }
    }
  }, media)

  t.equal(media.faces[0].descriptorModel, 'face-api')
  t.end()
})
