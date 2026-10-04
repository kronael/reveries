import assert from 'node:assert/strict'
import { spawnSync } from 'node:child_process'
import test from 'node:test'

import { assertParity } from './compare.mjs'

const parityBinary = process.env.PARITY_BIN
const oracleScript = new URL('./webapp_oracle.mjs', import.meta.url).pathname

function runOracle(request) {
  const result = spawnSync(process.execPath, [oracleScript], {
    input: JSON.stringify(request),
    stdio: ['pipe', 'pipe', 'pipe', 'pipe'],
    maxBuffer: 64 * 1024 * 1024,
  })
  if (result.status !== 0) {
    throw new Error(`webapp oracle failed: ${result.stderr?.toString()}`)
  }
  return JSON.parse(result.output[3].toString())
}

function runGo(request) {
  const result = spawnSync(parityBinary, ['server.webapp'], {
    input: JSON.stringify(request),
    maxBuffer: 64 * 1024 * 1024,
  })
  if (result.status !== 0) {
    throw new Error(`parity binary failed: ${result.stderr.toString()}`)
  }
  return JSON.parse(result.stdout.toString())
}

// The Go server injects the console script relative (RV74): its body is the
// oracle's with the root-absolute source made relative.
const relativeConsole = result => ({
  ...result,
  body: result.body.replace('src="/remote-console.js"', 'src="remote-console.js"'),
})

const relativePage =
  '<html><head><base href="./"><script>window.__homeGallery={}</script></head><body></body></html>'

// The Go server rewrites the first base tag whatever it holds (RV74), the
// oracle only the one that is exactly "/".
const rewrittenBase = basePath => result => ({
  ...result,
  body: result.body.replace('<base href="./">', `<base href="${basePath}">`),
})

const cases = [
  { label: 'a root base path is left alone', basePath: '/', state: {} },
  { label: 'a sub path rewrites the base tag', basePath: '/gallery/', state: {} },
  { label: 'a bare sub path rewrites the base tag', basePath: '/gallery', state: {} },
  { label: 'no base path leaves the tag alone', state: {} },
  {
    label: 'the remote console script is injected',
    basePath: '/',
    injectRemoteConsole: true,
    state: {},
    pinned: relativeConsole,
  },
  {
    label: 'a base path and the console combine',
    basePath: '/gallery/',
    injectRemoteConsole: true,
    state: {},
    pinned: relativeConsole,
  },
  {
    label: 'a relative base tag is left alone by the oracle and rewritten by Go',
    basePath: '/gallery/',
    page: relativePage,
    state: {},
    pinned: rewrittenBase('/gallery/'),
  },
  {
    label: 'a relative base tag stays under a root base path',
    basePath: '/',
    page: relativePage,
    state: {},
  },
  { label: 'the state is serialized', basePath: '/', state: { entries: [], disabled: ['edit'] } },
  {
    label: 'a nested state is serialized',
    basePath: '/',
    state: { pages: { mediaView: { disabled: ['nav'] } }, count: 3 },
  },
  { label: 'a null state is serialized', basePath: '/', state: null },
  { label: 'an empty array state is serialized', basePath: '/', state: [] },
  { label: 'a string state is serialized', basePath: '/', state: 'text' },
  { label: 'a numeric state is serialized', basePath: '/', state: 42 },
]

test('the webapp index injection matches the oracle', () => {
  const requests = cases.map(testCase => ({
    operation: 'webapp',
    basePath: testCase.basePath ?? '',
    injectRemoteConsole: testCase.injectRemoteConsole ?? false,
    state: testCase.state,
    page: testCase.page,
  }))
  const oracle = runOracle({ operation: 'batch', requests })
  const go = runGo({ operation: 'batch', requests })
  for (const [index, testCase] of cases.entries()) {
    const expected = testCase.pinned ? testCase.pinned(oracle.results[index]) : oracle.results[index]
    assertParity(`webapp ${testCase.label}`, go.results[index], expected)
  }
})

test('the pinned divergences are real', () => {
  const withConsole = runOracle({
    operation: 'webapp', basePath: '/', injectRemoteConsole: true, state: {},
  })
  assert.match(withConsole.body, /<script src="\/remote-console.js"><\/script>/)
  assert.match(
    runGo({ operation: 'webapp', basePath: '/', injectRemoteConsole: true, state: {} }).body,
    /<script src="remote-console.js"><\/script>/,
  )

  const base = { operation: 'webapp', basePath: '/gallery/', page: relativePage, state: {} }
  assert.match(runOracle(base).body, /<base href="\.\/">/)
  assert.match(runGo(base).body, /<base href="\/gallery\/">/)
})

test('the index page is never cached', () => {
  const request = { operation: 'webapp', basePath: '/', state: {} }
  const oracle = runOracle(request)
  assert.equal(oracle.contentType, 'text/html; charset=utf-8')
  assert.equal(oracle.cacheControl, 'no-store, no-cache')
  assertParity('index headers', runGo(request), oracle)
})

/** Verifies a one-field perturbation is rejected by the shared comparator. */
test('webapp parity comparator has teeth', () => {
  const request = { operation: 'webapp', basePath: '/gallery/', state: {} }
  const expected = runOracle(request)
  assert.match(expected.body, /<base href="\/gallery\/">/)
  const perturbed = structuredClone(expected)
  perturbed.body = perturbed.body.replace('/gallery/', '/other/')
  assert.throws(
    () => assertParity('perturbed page', perturbed, expected),
    /perturbed page parity mismatch/,
  )
})
