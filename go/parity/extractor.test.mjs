import assert from 'node:assert/strict'
import { spawnSync } from 'node:child_process'
import test from 'node:test'

import { assertParity } from './compare.mjs'

const parityBinary = process.env.PARITY_BIN

const oracleScript = new URL('./extractor_oracle.mjs', import.meta.url).pathname

function runOracle(request) {
  const result = spawnSync(process.execPath, [oracleScript], {
    input: JSON.stringify(request),
    stdio: ['pipe', 'pipe', 'pipe', 'pipe'],
    maxBuffer: 64 * 1024 * 1024,
  })
  if (result.status !== 0) {
    throw new Error(`extractor oracle failed: ${result.stderr?.toString()}`)
  }
  return JSON.parse(result.output[3].toString())
}

function runGo(request) {
  const result = spawnSync(parityBinary, ['extractor'], {
    input: JSON.stringify(request),
    maxBuffer: 64 * 1024 * 1024,
  })
  if (result.status !== 0) {
    throw new Error(`parity binary failed: ${result.stderr.toString()}`)
  }
  return JSON.parse(result.stdout.toString())
}

function assertBatchParity(label, requests) {
  const oracle = runOracle({ operation: 'batch', requests })
  const go = runGo({ operation: 'batch', requests })
  for (const [index, request] of requests.entries()) {
    assertParity(
      `${label} ${JSON.stringify(request).slice(0, 160)}`,
      go.results[index],
      oracle.results[index],
    )
  }
  return oracle.results
}

const embedding = { model: 'siglip', version: '1', data: [0.5, -0.25] }

const embeddingCases = [
  embedding,
  { model: 'siglip', version: '1', data: [0] },
  { model: 'siglip', version: '1', data: [] },
  { model: 'siglip', version: '1' },
  { model: 'siglip', version: 1, data: [0.5] },
  { model: 'clip', version: '1', data: [0.5] },
  { version: '1', data: [0.5] },
  { model: 'siglip', version: '1', data: [0.5, 'x'] },
  { model: 'siglip', version: '1', data: [0.5, null] },
  { model: 'siglip', version: '1', data: [[0.5]] },
  { model: 'siglip', version: '1', data: {} },
  { model: 'siglip', version: '1', data: 'x' },
  {},
  null,
  'string',
  42,
  [],
]

test('SigLIP embedding validation matches the oracle', () => {
  const results = assertBatchParity(
    'validate siglip',
    embeddingCases.map(data => ({ operation: 'validateSiglip', data })),
  )
  assert.ok(results.some(result => result.valid))
  assert.ok(results.some(result => !result.valid))
})

const previewSuffixes = ['image-preview-320.jpg', 'image-preview-800.jpg']

const options = {
  name: 'similarity embeddings',
  apiPath: '/embeddings',
  entrySuffix: 'semantic-embeddings.json',
  imagePreviewSuffixes: previewSuffixes,
  timeout: 5,
  validate: 'siglip',
}

const entry = (name, type, files, preview = 'preview-bytes') => ({
  sha1sum: name.repeat(40).slice(0, 40),
  indexName: 'files',
  filename: `${name}.jpg`,
  type,
  files,
  preview,
})

const ok = { status: 200, body: JSON.stringify(embedding) }

const scenarios = [
  {
    label: 'an image with a preview is fetched and stored',
    entries: [entry('a', 'image', ['image-preview-800.jpg'])],
    responses: [ok],
  },
  {
    label: 'a raw image is accepted too',
    entries: [entry('b', 'rawImage', ['image-preview-320.jpg'])],
    responses: [ok],
  },
  {
    label: 'the first matching preview suffix wins',
    entries: [entry('c', 'image', previewSuffixes)],
    responses: [ok],
  },
  {
    label: 'a video is skipped',
    entries: [entry('d', 'video', ['image-preview-800.jpg'])],
    responses: [ok],
  },
  {
    label: 'an entry without a preview is skipped',
    entries: [entry('e', 'image', [])],
    responses: [ok],
  },
  {
    label: 'an entry that already has the result is skipped',
    entries: [
      entry('f', 'image', ['image-preview-800.jpg', 'semantic-embeddings.json']),
    ],
    responses: [ok],
  },
  {
    label: 'a server error is logged and nothing is stored',
    entries: [entry('g', 'image', ['image-preview-800.jpg'])],
    responses: [{ status: 500, body: 'boom' }],
  },
  {
    label: 'a not found response is logged',
    entries: [entry('h', 'image', ['image-preview-800.jpg'])],
    responses: [{ status: 404, body: '{}' }],
  },
  {
    // 1xx is deliberately absent: the Node and Go test servers disagree on
    // emitting a bare informational response, which is a harness difference
    // rather than a client one.
    label: 'a multiple choices status is a failure too',
    entries: [entry('i', 'image', ['image-preview-800.jpg'])],
    responses: [{ status: 300, body: '{}' }],
  },
  {
    label: 'an empty successful body fails to parse',
    entries: [entry('n', 'image', ['image-preview-800.jpg'])],
    responses: [{ status: 204, body: '' }],
  },
  {
    label: 'a json null body fails validation',
    entries: [entry('o', 'image', ['image-preview-800.jpg'])],
    responses: [{ status: 200, body: 'null' }],
  },
  {
    label: 'an unparsable body is logged',
    entries: [entry('j', 'image', ['image-preview-800.jpg'])],
    responses: [{ status: 200, body: 'not json' }],
  },
  {
    label: 'an invalid embedding is rejected before it is stored',
    entries: [entry('k', 'image', ['image-preview-800.jpg'])],
    responses: [{ status: 200, body: JSON.stringify({ model: 'clip' }) }],
  },
  {
    label: 'a successful entry after a failure repays the error budget',
    entries: [
      entry('l', 'image', ['image-preview-800.jpg']),
      entry('m', 'image', ['image-preview-800.jpg']),
    ],
    responses: [{ status: 500, body: '' }, ok],
  },
  {
    label: 'repeated failures stop the extractor',
    entries: Array.from({ length: 9 }, (_value, index) =>
      entry(String.fromCharCode(112 + index), 'image', ['image-preview-800.jpg']),
    ),
    responses: Array.from({ length: 9 }, () => ({ status: 500, body: '' })),
  },
  {
    label: 'a mixed run keeps processing after single failures',
    entries: [
      entry('u', 'image', ['image-preview-800.jpg']),
      entry('v', 'video', ['image-preview-800.jpg']),
      entry('w', 'image', ['image-preview-800.jpg']),
      entry('x', 'image', []),
      entry('y', 'image', ['image-preview-320.jpg']),
    ],
    responses: [{ status: 500, body: '' }, ok, ok],
  },
  {
    label: 'without a validator any json body is stored',
    validate: null,
    entries: [entry('z', 'image', ['image-preview-800.jpg'])],
    responses: [{ status: 200, body: JSON.stringify({ objects: [1, 2] }) }],
  },
]

test('api extractor scenarios match the oracle', () => {
  for (const scenario of scenarios) {
    const request = {
      operation: 'apiEntry',
      options: {
        ...options,
        validate: scenario.validate === null ? null : options.validate,
      },
      entries: scenario.entries,
      responses: scenario.responses,
    }
    assertParity(`api extractor ${scenario.label}`, runGo(request), runOracle(request))
  }
})

test('the error budget stops requests after the threshold', () => {
  const failing = Array.from({ length: 9 }, (_value, index) =>
    entry(String.fromCharCode(97 + index), 'image', ['image-preview-800.jpg']),
  )
  const request = {
    operation: 'apiEntry',
    options,
    entries: failing,
    responses: Array.from({ length: 9 }, () => ({ status: 500, body: '' })),
  }
  const oracle = runOracle(request)

  // Six failures raise the counter past the threshold of five, so the
  // remaining entries are never requested.
  assert.equal(oracle.requests.length, 6)
  assert.equal(oracle.writes.length, 0)
  assert.ok(
    oracle.logs.some(entry => entry.msg == 'Too many errors. Skip processing of similarity embeddings'),
  )
  assertParity('error budget', runGo(request), oracle)
})

test('the posted request carries the preview bytes', () => {
  const request = {
    operation: 'apiEntry',
    options,
    entries: [entry('a', 'image', ['image-preview-800.jpg'], 'binary-preview')],
    responses: [ok],
  }
  const oracle = runOracle(request)
  assert.deepEqual(oracle.requests, [
    {
      path: '/embeddings',
      method: 'POST',
      contentType: 'image/jpeg',
      body: 'binary-preview',
    },
  ])
  assertParity('request shape', runGo(request), oracle)
})

/** Verifies a one-field perturbation is rejected by the shared comparator. */
test('extractor parity comparator has teeth', () => {
  const request = {
    operation: 'apiEntry',
    options,
    entries: [entry('a', 'image', ['image-preview-800.jpg'])],
    responses: [ok],
  }
  const expected = runOracle(request)
  const perturbed = structuredClone(expected)
  perturbed.writes[0].suffix = 'other.json'
  assert.throws(
    () => assertParity('perturbed scenario', perturbed, expected),
    /perturbed scenario parity mismatch/,
  )
})
