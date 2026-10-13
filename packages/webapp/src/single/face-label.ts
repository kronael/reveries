import type { Face } from '../api/models'

export function faceLabel(face: Face) {
  if (face.descriptorModel?.startsWith('opencv/face_recognition_sface')) return 'Face'
  const gender = !face.gender || face.gender === 'unknown' ? 'Face' : face.gender
  return face.age == null ? gender : `${gender} (~${face.age.toFixed()}y)`
}
