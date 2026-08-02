import { getEntryMetaByKey } from './utils.js'

const atob = bytes => Buffer.from(bytes).toString('base64')

const browserEncoder = values => {
  const normalized = values
    .filter((_, i) => i % 3 === 0)
    .map(value => +(3 * Math.sqrt(Math.min(1, Math.max(0, value / 2.875)))).toFixed())
  const len = Math.ceil(normalized.length / 4)
  const bytes = new Uint8Array(len)
  for (let i = 0; i < len; i++) {
    bytes[i] = ((normalized[i * 4] & 3) << 6) ^
      (((normalized[i * 4 + 1] || 0) & 3) << 4) ^
      (((normalized[i * 4 + 2] || 0) & 3) << 2) ^
      ((normalized[i * 4 + 3] || 0) & 3)
  }
  return atob(bytes)
}

const getSimilarityHash = entry => {
  const embeddings = getEntryMetaByKey(entry, 'similarityEmbeddings') ||
    getEntryMetaByKey(entry, 'semanticEmbeddings')
  if (
    !embeddings ||
    embeddings.model == 'siglip' ||
    !embeddings.data ||
    !embeddings.data.length
  ) {
    return false
  }
  return browserEncoder(embeddings.data)
}

const getSemanticEmbedding = entry => {
  const embeddings = getEntryMetaByKey(entry, 'semanticEmbeddings')
  if (
    embeddings?.model != 'siglip' ||
    typeof embeddings.version != 'string' ||
    !Array.isArray(embeddings.data) ||
    !embeddings.data.length ||
    !embeddings.data.every(Number.isFinite)
  ) {
    return false
  }
  return {
    schema: 1,
    model: embeddings.model,
    version: embeddings.version,
    dimensions: embeddings.data.length,
    encoding: 'float32',
    data: embeddings.data,
  }
}

export const similarityMapper = {
  name: 'similarityMapper',
  mapEntry(entry, media) {
    const similarityHash = getSimilarityHash(entry)
    if (similarityHash) {
      media.similarityHash = similarityHash
    }
    const semanticEmbedding = getSemanticEmbedding(entry)
    if (semanticEmbedding) {
      media.semanticEmbedding = semanticEmbedding
    }
  }
}
