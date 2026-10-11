import { test, expect } from '@playwright/test'

/**
 * The AI half of the gallery. These assert what is actually present in the
 * served data rather than that a service is reachable, because extraction can
 * finish successfully having produced nothing. See BUGS.md RV32.
 *
 * Set EXPECT_ML=1 once a library has been extracted with the ML service up;
 * without it these report what is missing instead of failing a gallery that
 * was deliberately built without ML.
 */

const expectML = process.env.EXPECT_ML === '1'

test('reports how much of the library carries semantic embeddings', async ({ request }) => {
  const database = await (await request.get('api/database.json')).json()
  const total = database.data.length
  const withEmbedding = database.data.filter(entry => entry.semanticEmbedding).length

  console.log(`semantic embeddings: ${withEmbedding}/${total}`)

  if (!expectML && withEmbedding === 0) return
  expect(withEmbedding, 'entries carrying a semantic embedding').toBeGreaterThan(0)
})

test('an embedding names the model and dimensions it came from', async ({ request }) => {
  const database = await (await request.get('api/database.json')).json()
  const embedded = database.data.filter(entry => entry.semanticEmbedding)
  if (!embedded.length) {
    expect(expectML, 'EXPECT_ML=1 requires semantic embeddings').toBe(false)
    return
  }

  for (const entry of embedded) {
    const embedding = entry.semanticEmbedding
    expect(embedding.model, `model of ${entry.id}`).toBeTruthy()
    expect(embedding.dimensions, `dimensions of ${entry.id}`).toBeGreaterThan(0)
    if (Object.hasOwn(embedding, 'revision')) {
      expect(embedding.revision, `revision of ${entry.id}`).toBeTruthy()
    } else {
      expect({
        schema: embedding.schema,
        model: embedding.model,
        version: embedding.version,
        dimensions: embedding.dimensions,
      }, `legacy identity of ${entry.id}`).toEqual({
        schema: 1,
        model: 'siglip',
        version: 'siglip-base-patch16-256',
        dimensions: 768,
      })
    }
    expect(Array.isArray(embedding.data), `data of ${entry.id}`).toBe(true)
    expect(embedding.data.length, `vector length of ${entry.id}`)
      .toBe(embedding.dimensions)
  }

  // Every entry must share one space, or comparisons between them are
  // meaningless.
  const spaces = new Set(embedded.map(e =>
    `${e.semanticEmbedding.model}@${e.semanticEmbedding.dimensions}`))
  expect(spaces.size, `embedding spaces present: ${[...spaces].join(', ')}`).toBe(1)
})

test('reports object and face coverage', async ({ request }) => {
  const database = await (await request.get('api/database.json')).json()
  const total = database.data.length
  const objects = database.data.filter(e => e.objects?.length).length
  const faces = database.data.filter(e => e.faces?.length).length
  console.log(`objects: ${objects}/${total}  faces: ${faces}/${total}`)

  if (expectML) {
    // Detection legitimately finds nothing in some photos, so the assertion is
    // that the fields exist, not that they are populated.
    for (const entry of database.data) {
      expect(Object.hasOwn(entry, 'objects'), `objects field of ${entry.id}`).toBe(true)
      expect(Object.hasOwn(entry, 'faces'), `faces field of ${entry.id}`).toBe(true)
      expect(Array.isArray(entry.objects), `objects of ${entry.id}`).toBe(true)
      expect(Array.isArray(entry.faces), `faces of ${entry.id}`).toBe(true)
    }
  }
})
