import assert from 'node:assert/strict'
import { spawnSync } from 'node:child_process'
import test from 'node:test'

import { assertParity } from './compare.mjs'

const parityBinary = process.env.PARITY_BIN
const oracleScript = new URL('./social_oracle.mjs', import.meta.url).pathname

function runOracle(request) {
  const result = spawnSync(process.execPath, [oracleScript], {
    input: JSON.stringify(request),
    stdio: ['pipe', 'pipe', 'pipe', 'pipe'],
    maxBuffer: 64 * 1024 * 1024,
  })
  if (result.status !== 0) {
    throw new Error(`social oracle failed: ${result.stderr?.toString()}`)
  }
  return JSON.parse(result.output[3].toString())
}

function runGo(request) {
  const result = spawnSync(parityBinary, ['server.social'], {
    input: JSON.stringify(request),
    maxBuffer: 64 * 1024 * 1024,
  })
  if (result.status !== 0) {
    throw new Error(`parity binary failed: ${result.stderr.toString()}`)
  }
  return JSON.parse(result.stdout.toString())
}

const entry = extra => ({
  id: '0123456789abcdef',
  files: [{ filename: 'holiday/beach.jpg' }],
  previews: [
    '01/23/456-image-preview-320.jpg',
    '01/23/456-image-preview-1920.jpg',
    '01/23/456-image-preview-800.jpg',
    '01/23/456-video-preview-720.mp4',
  ],
  model: 'Pixel 8',
  iso: '400',
  shutterSpeed: '1/125',
  aperture: '2.8',
  focalLength: '27',
  width: '4032',
  height: '3024',
  ...extra,
})

const cases = [
  { label: 'a view page injects tags', path: '/view/0123456', entry: entry() },
  { label: 'a share page injects tags', path: '/share/0123456', entry: entry() },
  { label: 'no entry leaves the page alone', path: '/view/0123456', entry: null },
  { label: 'a short id is not looked up', path: '/view/abc', entry: entry() },
  { label: 'a non word id is not looked up', path: '/view/a-b-c', entry: entry() },
  { label: 'another route is untouched', path: '/other/0123456', entry: entry() },
  {
    label: 'a configured public url wins',
    path: '/view/0123456',
    entry: entry(),
    config: { server: { publicUrl: 'https://gallery.example.com/' } },
  },
  {
    label: 'a base path is used when no public url is set',
    path: '/view/0123456',
    entry: entry(),
    config: { server: { basePath: '/gallery/' } },
  },
  {
    label: 'missing camera settings shrink the description',
    path: '/view/0123456',
    entry: entry({ iso: '', aperture: '', focalLength: '' }),
  },
  {
    label: 'a bare filename needs no directory strip',
    path: '/view/0123456',
    entry: entry({ files: [{ filename: 'beach.jpg' }] }),
  },
  {
    label: 'a windows path is stripped too',
    path: '/view/0123456',
    entry: entry({ files: [{ filename: 'C:\\photos\\beach.jpg' }] }),
  },
  {
    label: 'a single image preview is selected',
    path: '/view/0123456',
    entry: entry({ previews: ['01/23/456-image-preview-800.jpg'] }),
  },
  {
    label: 'the last image preview wins because the sort never reorders',
    path: '/view/0123456',
    entry: entry({
      previews: [
        '01/23/456-image-preview-1920.jpg',
        '01/23/456-image-preview-320.jpg',
      ],
    }),
  },
]

test('social meta tag injection matches the oracle', () => {
  const requests = cases.map(testCase => ({
    operation: 'socialMetaTags',
    path: testCase.path,
    headers: { host: 'localhost:3000' },
    config: testCase.config ?? { server: {} },
    entry: testCase.entry,
  }))
  const oracle = runOracle({ operation: 'batch', requests })
  const go = runGo({ operation: 'batch', requests })
  for (const [index, testCase] of cases.entries()) {
    assertParity(`social ${testCase.label}`, go.results[index], oracle.results[index])
  }
  assert.ok(oracle.results.some(result => result.injected))
  assert.ok(oracle.results.some(result => !result.injected))
})

test('the injected tags carry the swapped dimensions of the oracle', () => {
  const request = {
    operation: 'socialMetaTags',
    path: '/view/0123456',
    headers: { host: 'localhost:3000' },
    config: { server: {} },
    entry: entry(),
  }
  const oracle = runOracle(request)
  // The oracle reports the entry height as the image width and vice versa.
  assert.match(oracle.head, /og:image:width" content="3024"/)
  assert.match(oracle.head, /og:image:height" content="4032"/)
  assertParity('swapped dimensions', runGo(request), oracle)
})

/** Verifies a one-field perturbation is rejected by the shared comparator. */
test('social parity comparator has teeth', () => {
  const request = {
    operation: 'socialMetaTags',
    path: '/view/0123456',
    headers: { host: 'localhost:3000' },
    config: { server: {} },
    entry: entry(),
  }
  const expected = runOracle(request)
  const perturbed = structuredClone(expected)
  perturbed.head = perturbed.head.replace('article', 'website')
  assert.throws(
    () => assertParity('perturbed head', perturbed, expected),
    /perturbed head parity mismatch/,
  )
})
