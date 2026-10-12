import type { TDatabaseEntry } from '@home-gallery/types/browser'

export function faceLabel(face: NonNullable<TDatabaseEntry['faces']>[number]) {
  if (face.descriptorModel?.startsWith('opencv/face_recognition_sface')) return 'Face'
  const gender = face.gender === 'unknown' ? 'Face' : face.gender
  return face.age == null ? gender : `${gender} (~${face.age.toFixed()}y)`
}
