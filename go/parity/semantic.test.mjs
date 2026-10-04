import assert from 'node:assert/strict'
import { spawn } from 'node:child_process'
import { createServer } from 'node:http'
import test from 'node:test'

import { assertParity } from './compare.mjs'
import { fixtureEntries } from './query_cases.mjs'

const parityBinary = process.env.PARITY_BIN
const scripts = {
  'query.run': new URL('./query_run_oracle.mjs', import.meta.url).pathname,
  'query.transform': new URL('./query_transform_oracle.mjs', import.meta.url).pathname,
  'server.text-embed': new URL('./text_embed_oracle.mjs', import.meta.url).pathname,
}

const closedPort = 'http://127.0.0.1:1'

/** Runs a child process to its end and parses what it wrote to `output(child)`. */
function collect(command, args, input, output) {
  return new Promise((resolve, reject) => {
    const child = spawn(command, args, { stdio: ['pipe', 'pipe', 'pipe', 'pipe'] })
    const chunks = []
    const errors = []
    output(child).on('data', chunk => chunks.push(chunk))
    child.stderr.on('data', chunk => errors.push(chunk))
    child.stdin.end(JSON.stringify(input))
    child.on('error', reject)
    child.on('close', code => {
      if (code !== 0) {
        reject(new Error(`${command} ${args.join(' ')} failed: ${Buffer.concat(errors)}`))
        return
      }
      resolve(JSON.parse(Buffer.concat(chunks).toString()))
    })
  })
}

const runOracle = (component, request) =>
  collect(process.execPath, [scripts[component]], request, child => child.stdio[3])

const runGo = (component, request) =>
  collect(parityBinary, [component], request, child => child.stdout)

const vector = (version, data) => ({
  status: 200,
  body: JSON.stringify({ model: 'siglip', version, data }),
})

/**
 * An inference service on a free port of this process. It answers by the
 * lowercased text it was asked for and records the texts. Both sides are run
 * against it in turn, so each side's requests can be told apart.
 */
async function startStub(answers) {
  const calls = []
  const server = createServer((request, response) => {
    const chunks = []
    request.on('data', chunk => chunks.push(chunk))
    request.on('end', () => {
      let text
      try {
        text = JSON.parse(Buffer.concat(chunks).toString()).text
      } catch {
        text = undefined
      }
      calls.push(text ?? null)
      const answer = typeof text == 'string'
        ? answers[text.toLowerCase()] ?? { status: 422, body: '{"error":{"message":"unknown text"}}' }
        : { status: 422, body: '{"error":{"message":"text required"}}' }
      response.writeHead(answer.status, { 'content-type': 'application/json' })
      response.end(answer.body)
    })
  })
  await new Promise(resolve => server.listen(0, '127.0.0.1', resolve))
  return {
    url: `http://127.0.0.1:${server.address().port}`,
    calls,
    reset: () => calls.splice(0),
    close: () => new Promise(resolve => server.close(resolve)),
  }
}

const cosine = (a, b) => {
  let dot = 0
  let magnitudeA = 0
  let magnitudeB = 0
  for (let index = 0; index < a.length; index++) {
    dot += a[index] * b[index]
    magnitudeA += a[index] * a[index]
    magnitudeB += b[index] * b[index]
  }
  const denominator = Math.sqrt(magnitudeA) * Math.sqrt(magnitudeB)
  return denominator ? dot / denominator : -1
}

const step = (value, ulps) => {
  const view = new DataView(new ArrayBuffer(8))
  view.setFloat64(0, value)
  view.setBigUint64(0, view.getBigUint64(0) + BigInt(ulps))
  return view.getFloat64(0)
}

/** The vectors against [1, 0, 0, 0] that lie on either side of the cutoff. */
function cutoffVectors() {
  const query = [1, 0, 0, 0]
  const center = Math.sqrt(399)
  let atCutoff
  let belowCutoff
  for (let ulps = -64; ulps <= 64; ulps++) {
    const data = [1, step(center, ulps), 0, 0]
    const similarity = cosine(data, query)
    if (similarity >= 0.05) atCutoff = data
    else if (!belowCutoff) belowCutoff = data
  }
  assert.ok(atCutoff && belowCutoff, 'the cutoff lies within 64 ulps')
  assert.ok(cosine(belowCutoff, query) < 0.05)
  assert.ok(cosine(belowCutoff, query) > 0.0499999999)
  return { atCutoff, belowCutoff }
}

const stored = (data, overrides = {}) => ({
  schema: 1,
  model: 'siglip',
  version: 'v1',
  encoding: 'float32',
  dimensions: data.length,
  data,
  ...overrides,
})

function syntheticEntries() {
  const { atCutoff, belowCutoff } = cutoffVectors()
  const entry = (day, name, extra) => ({
    id: day.toString(16).padStart(40, '0'),
    type: 'image',
    date: `2026-01-${String(day).padStart(2, '0')}T00:00:00.000Z`,
    width: 100 + day,
    files: [{ filename: `${name}.jpg` }],
    ...extra,
  })
  return [
    entry(1, 'same-space', { tags: ['pets'], semanticEmbedding: stored([1, 0, 0, 0]) }),
    entry(2, 'diagonal', { tags: ['pets'], semanticEmbedding: stored([1, 1, 0, 0]) }),
    entry(3, 'other-version', { semanticEmbedding: stored([1, 0, 0, 0], { version: 'v0' }) }),
    entry(4, 'other-model', { semanticEmbedding: stored([1, 0, 0, 0], { model: 'clip' }) }),
    entry(5, 'other-dimensions', { semanticEmbedding: stored([1, 0, 0]) }),
    entry(6, 'schema-text', { semanticEmbedding: stored([1, 2, 0, 0], { schema: '1' }) }),
    entry(7, 'missing', {}),
    entry(8, 'at-cutoff', { semanticEmbedding: stored(atCutoff) }),
    entry(9, 'below-cutoff', { semanticEmbedding: stored(belowCutoff) }),
  ]
}

const filenameOf = (entries, id) => entries.find(entry => entry.id == id).files[0].filename

const semanticRows = [
  'semantic:dog',
  'semantic:"dog"',
  'semantic:dog tag:pets',
  'semantic:dog order by date',
  'semantic:dog order by width asc',
  'semantic:""',
  'semantic:"   "',
  'semantic:dog or semantic:cat',
  'semantic:dog and semantic:cat',
  'semantic:cat or semantic:dog',
  'not semantic:dog',
  'semantic:mismatch',
  'semantic:dog semantic:Dog',
  'semantic:DOG order by semantic asc',
  'order by semantic',
  'dog',
]

async function runBoth(request) {
  const stub = await startStub(request.answers)
  try {
    const message = { ...request, apiServerUrl: stub.url }
    delete message.answers
    const oracle = await runOracle('query.run', message)
    const oracleCalls = stub.reset()
    const go = await runGo('query.run', message)
    const goCalls = stub.reset()
    return { oracle, go, oracleCalls, goCalls }
  } finally {
    await stub.close()
  }
}

test('semantic terms select the entries the oracle selects, in its order', async () => {
  const entries = syntheticEntries()
  const { oracle, go, oracleCalls, goCalls } = await runBoth({
    entries,
    queries: semanticRows,
    answers: {
      dog: vector('v1', [1, 0, 0, 0]),
      cat: vector('v1', [0, 1, 0, 0]),
      mismatch: vector('v2', [1, 0, 0, 0]),
    },
  })
  semanticRows.forEach((text, index) => {
    assertParity(`query ${JSON.stringify(text)}`, go.results[index], oracle.results[index])
  })
  assert.deepEqual(goCalls, oracleCalls, 'the requests each side made')

  const names = text => oracle.results[semanticRows.indexOf(text)].ids.map(id => filenameOf(entries, id))
  assert.deepEqual(names('semantic:dog'), [
    'same-space.jpg', 'diagonal.jpg', 'schema-text.jpg', 'at-cutoff.jpg',
  ])
  assert.ok(!names('semantic:dog').includes('below-cutoff.jpg'))
  for (const excluded of ['other-version', 'other-model', 'other-dimensions', 'missing']) {
    assert.ok(!names('semantic:dog').includes(`${excluded}.jpg`), excluded)
  }
  assert.deepEqual(names('semantic:dog tag:pets'), ['same-space.jpg', 'diagonal.jpg'])
  assert.deepEqual(names('semantic:""'), [])
  assert.deepEqual(names('semantic:mismatch'), [])
  assert.equal(names('not semantic:dog').length, entries.length - 4)
  assert.deepEqual(names('semantic:dog order by width asc')[0], 'same-space.jpg')
  assert.deepEqual(oracleCalls, ['dog', 'cat', 'mismatch'])
})

test('semantic terms select the entries the oracle selects over the fixture gallery', async () => {
  const entries = fixtureEntries()
  const embeddingOf = filename =>
    entries.find(entry => entry.files[0].filename == filename).semanticEmbedding
  const retriever = embeddingOf('golden-retriever.jpg')
  const cat = embeddingOf('cat-window.jpg')
  const { oracle, go, oracleCalls, goCalls } = await runBoth({
    entries,
    queries: semanticRows,
    answers: {
      dog: vector(retriever.version, retriever.data),
      cat: vector(cat.version, cat.data),
      mismatch: vector('other', retriever.data),
    },
  })
  semanticRows.forEach((text, index) => {
    assertParity(`query ${JSON.stringify(text)}`, go.results[index], oracle.results[index])
  })
  assert.deepEqual(goCalls, oracleCalls, 'the requests each side made')

  const first = text => filenameOf(entries, oracle.results[semanticRows.indexOf(text)].ids[0])
  assert.equal(first('semantic:dog'), 'golden-retriever.jpg')
  assert.deepEqual(oracle.results[semanticRows.indexOf('semantic:mismatch')].ids, [])
})

test('a semantic term the service cannot answer fails the query as it fails the oracle', async () => {
  const entries = syntheticEntries()
  const queries = ['semantic:down', 'semantic:bad', 'semantic:garbage', 'semantic:unknown', 'semantic:dog']
  const { oracle, go } = await runBoth({
    entries,
    queries,
    answers: {
      dog: vector('v1', [1, 0, 0, 0]),
      down: { status: 503, body: '{"error":{"message":"model loading"}}' },
      bad: { status: 200, body: '{"model":"clip","version":"v1","data":[1]}' },
      garbage: { status: 200, body: 'nonsense' },
    },
  })
  queries.forEach((text, index) => {
    assertParity(`query ${JSON.stringify(text)}`, go.results[index], oracle.results[index])
  })
  assert.deepEqual(oracle.results.slice(0, 4).map(result => result.cause), [
    'Semantic search failed: model loading',
    'Semantic search failed: invalid ML API response',
    'Semantic search failed: invalid ML API response',
    'Semantic search failed: unknown text',
  ])
  assert.equal(oracle.results[0].error, 'Failed to prepare query')
  assert.equal(oracle.results[4].ids.length, 4)
})

test('a semantic term without a service fails the query as it fails the oracle', async () => {
  const entries = syntheticEntries()
  const queries = ['semantic:dog', 'semantic:""', 'order by semantic', 'dog']

  for (const apiServerUrl of ['', closedPort]) {
    const request = { entries, queries, apiServerUrl }
    const oracle = await runOracle('query.run', request)
    const go = await runGo('query.run', request)
    assertParity(`semantic:"" with ${JSON.stringify(apiServerUrl)}`, go.results.slice(1), oracle.results.slice(1))
    assert.equal(go.results[0].error, oracle.results[0].error)
    assert.equal(oracle.results[0].error, 'Failed to prepare query')
    if (apiServerUrl == '') {
      assert.equal(oracle.results[0].cause, 'Semantic search failed: ML API is not configured')
      assert.deepEqual(go.results[0], oracle.results[0])
    }
  }
})

// The oracle matches every entry for a comparison nothing serves. The Go
// server answers it with an error instead.
test('an equality on semantic is refused where the oracle matches every entry', async () => {
  const entries = syntheticEntries()
  const request = { entries, queries: ['semantic=dog'], apiServerUrl: closedPort }
  const oracle = await runOracle('query.run', request)
  const go = await runGo('query.run', request)
  assert.equal(oracle.results[0].ids.length, entries.length)
  assert.deepEqual(go.results[0], { error: 'Unknown cmp mapping. key=semantic, op==' })
})

const transformRows = [
  'semantic:dog',
  'semantic:"a dog"',
  'semantic:dog tag:pets',
  'not semantic:dog',
  '(semantic:dog)',
  'semantic:dog or semantic:cat',
  'semantic:dog semantic:cat',
  'semantic:dog order by date',
  'semantic:dog order by width asc',
  'order by semantic',
  'semantic=dog',
  'semantic:""',
  'dog semantic:cat',
  'dog',
  'tag:a or tag:b semantic:dog',
]

test('the tree a semantic term is transformed into matches the oracle', async () => {
  const stub = await startStub({
    dog: vector('v1', [1, 0]),
    cat: vector('v1', [0, 1]),
    'a dog': vector('v1', [1, 0]),
  })
  try {
    const request = { queries: transformRows, apiServerUrl: stub.url }
    const oracle = await runOracle('query.transform', request)
    const go = await runGo('query.transform', request)
    transformRows.forEach((text, index) => {
      assertParity(`query ${JSON.stringify(text)}`, go.results[index], oracle.results[index])
    })
    const rows = text => oracle.results[transformRows.indexOf(text)]
    assert.equal(rows('semantic:dog').ast.orderBy.value.value, 'semantic')
    assert.equal(rows('semantic:dog order by date').ast.orderBy.value.value, 'date')
    assert.equal(rows('dog').ast.orderBy, undefined)
  } finally {
    await stub.close()
  }
})

const embedding = { model: 'siglip', version: 'v1', data: [0.5, -1, 0.002] }

const textEmbedAnswers = {
  dog: { status: 200, body: JSON.stringify(embedding) },
  cat: { status: 200, body: JSON.stringify({ ...embedding, data: [1, 0, 1e-7, 1e21] }) },
  down: { status: 503, body: '{"error":{"message":"model loading"}}' },
  garbage: { status: 200, body: 'nonsense' },
  nothing: { status: 204, body: '' },
}

const json = body => ({ contentType: 'application/json', body: JSON.stringify(body) })

// A refused body is answered with an HTML page by the oracle and a JSON error
// by the Go server; only the status is compared.
const textEmbedCases = [
  { name: 'an embedding', ...json({ text: 'dog' }) },
  { name: 'an embedding with long numbers', ...json({ text: 'cat' }) },
  { name: 'the service is loading', ...json({ text: 'down' }) },
  { name: 'the service answers text', ...json({ text: 'garbage' }) },
  { name: 'the service answers nothing', ...json({ text: 'nothing' }) },
  { name: 'the service refuses an unknown text', ...json({ text: 'zebra' }) },
  { name: 'an array body', contentType: 'application/json', body: '[1, 2]' },
  { name: 'a json body with a charset', contentType: 'application/json; charset=utf-8', body: '{"text": "dog"}' },
  { name: 'a text body', contentType: 'text/plain', body: '{"text":"dog"}' },
  { name: 'a body without a type', contentType: null, body: '{"text":"dog"}' },
  { name: 'an empty json body', contentType: 'application/json', body: '' },
  { name: 'a body that is not json', refused: true, contentType: 'application/json', body: '{"text":' },
  { name: 'a json string', refused: true, contentType: 'application/json', body: '"dog"' },
  { name: 'a body with trailing text', refused: true, contentType: 'application/json', body: '{"text":"dog"}x' },
  {
    name: 'a body of two megabytes',
    refused: true,
    contentType: 'application/json',
    body: JSON.stringify({ text: 'a'.repeat(2 << 20) }),
  },
]

const strip = (cases, results) =>
  results.map((result, index) => (cases[index].refused ? { status: result.status } : result))

async function compareTextEmbed(url, timeout, cases) {
  const request = { url, timeout, cases: cases.map(({ contentType, body }) => ({ contentType, body })) }
  const oracle = await runOracle('server.text-embed', request)
  const go = await runGo('server.text-embed', request)
  return {
    oracle: strip(cases, oracle.results),
    go: strip(cases, go.results),
  }
}

test('text-embed answers what the oracle route answers', async () => {
  const stub = await startStub(textEmbedAnswers)
  try {
    const { oracle, go } = await compareTextEmbed(stub.url, 5, textEmbedCases)
    textEmbedCases.forEach((test, index) => {
      assertParity(test.name, go[index], oracle[index])
    })

    const byName = name => oracle[textEmbedCases.findIndex(test => test.name == name)]
    assert.deepEqual(byName('an embedding'), { status: 200, body: embedding })
    assert.equal(byName('the service is loading').status, 503)
    assert.equal(byName('the service answers text').status, 502)
    assert.equal(byName('the service answers nothing').status, 502)
    assert.equal(byName('the service refuses an unknown text').status, 422)
    assert.equal(byName('a text body').status, 422)
    assert.equal(byName('an empty json body').status, 422)
    assert.equal(byName('a body of two megabytes').status, 413)
    assert.equal(byName('a json string').status, 400)
  } finally {
    await stub.close()
  }
})

test('text-embed answers 503 without a service and 502 when it is unreachable', async () => {
  const cases = [json({ text: 'dog' })]
  const unconfigured = await compareTextEmbed('', 5, cases)
  assertParity('no service', unconfigured.go, unconfigured.oracle)
  assert.equal(unconfigured.oracle[0].status, 503)
  assert.equal(unconfigured.oracle[0].body.error.code, 'ml_api_unconfigured')

  const unreachable = await compareTextEmbed(closedPort, 5, cases)
  assertParity('closed port', unreachable.go, unreachable.oracle)
  assert.equal(unreachable.oracle[0].status, 502)
  assert.equal(unreachable.oracle[0].body.error.code, 'ml_api_unavailable')
})

/** Verifies a one-id perturbation is rejected by the shared comparator. */
test('semantic parity comparator has teeth on ids', async () => {
  const entries = syntheticEntries()
  const stub = await startStub({ dog: vector('v1', [1, 0, 0, 0]) })
  try {
    const expected = await runOracle('query.run', {
      entries, queries: ['semantic:dog'], apiServerUrl: stub.url,
    })
    const perturbed = structuredClone(expected)
    perturbed.results[0].ids.reverse()
    assert.throws(
      () => assertParity('perturbed ids', perturbed, expected),
      /perturbed ids parity mismatch/,
    )
  } finally {
    await stub.close()
  }
})

/** Verifies a one-status perturbation is rejected by the shared comparator. */
test('semantic parity comparator has teeth on statuses', async () => {
  const stub = await startStub(textEmbedAnswers)
  try {
    const { oracle } = await compareTextEmbed(stub.url, 5, [json({ text: 'dog' })])
    const perturbed = structuredClone(oracle)
    perturbed[0].status = 201
    assert.throws(
      () => assertParity('perturbed status', perturbed, oracle),
      /perturbed status parity mismatch/,
    )
  } finally {
    await stub.close()
  }
})
