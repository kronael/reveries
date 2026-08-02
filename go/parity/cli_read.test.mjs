import assert from 'node:assert/strict'
import { spawnSync } from 'node:child_process'
import { mkdtempSync, writeFileSync } from 'node:fs'
import { tmpdir } from 'node:os'
import path from 'node:path'
import test from 'node:test'

import { assertParity } from './compare.mjs'

const parityBinary = process.env.PARITY_BIN
const oracleScript = new URL('./cli_read_oracle.mjs', import.meta.url).pathname

function runOracle(request) {
  const result = spawnSync(process.execPath, [oracleScript], {
    input: JSON.stringify(request),
    stdio: ['pipe', 'pipe', 'pipe', 'pipe'],
    maxBuffer: 16 * 1024 * 1024,
  })
  if (result.status !== 0) {
    throw new Error(`cli read oracle failed: ${result.stderr?.toString()}`)
  }
  return JSON.parse(result.output[3].toString())
}

function runGo(request) {
  const result = spawnSync(parityBinary, ['cli.read'], {
    input: JSON.stringify(request),
    maxBuffer: 16 * 1024 * 1024,
  })
  if (result.status !== 0) {
    throw new Error(`parity binary failed: ${result.stderr.toString()}`)
  }
  return JSON.parse(result.stdout.toString())
}

const root = mkdtempSync(path.join(tmpdir(), 'read-parity-'))
const env = { HOME: '/home/tester' }

const write = (name, content) => {
  const file = path.join(root, name)
  writeFileSync(file, content, 'utf-8')
  return file
}

test('the configuration format is recognised like the oracle', () => {
  const files = [
    'gallery.config.yml', 'gallery.config.yaml', 'GALLERY.CONFIG.YML',
    'gallery.config.json', 'GALLERY.CONFIG.JSON', 'gallery.config.txt',
    'gallery.config', 'gallery.yml.txt', '.yml', 'config.YaMl',
  ]
  for (const name of files) {
    const file = path.join(root, name)
    const oracle = runOracle({ configFile: file, env })
    const go = runGo({ configFile: file, env })
    // Only the refusal of an unknown extension is compared here; a known
    // extension fails later because the file does not exist.
    const unknown = /Unknown file extension/
    assert.equal(
      unknown.test(oracle.error ?? ''),
      unknown.test(go.error ?? ''),
      `${name}: oracle ${oracle.error}, go ${go.error}`,
    )
  }
})

test('an unknown extension is refused with the same message', () => {
  const file = path.join(root, 'gallery.config.txt')
  const oracle = runOracle({ configFile: file, env })
  assert.match(oracle.error, /^Unknown file extension of '.*'\. Expect a \.yaml or \.json file$/)
  assertParity('unknown extension', runGo({ configFile: file, env }), oracle)
})

test('a missing file is reported with the same message', () => {
  const file = path.join(root, 'absent.json')
  const oracle = runOracle({ configFile: file, env })
  assert.match(oracle.error, /^Configuration file .* does not exist$/)
  assertParity('missing file', runGo({ configFile: file, env }), oracle)
})

const configs = [
  { label: 'an empty object', raw: '{}' },
  { label: 'a source list', raw: '{"sources":[{"dir":"~/Pictures"}]}' },
  { label: 'sources as strings', raw: '{"sources":["/photos"]}' },
  { label: 'a configured base directory', raw: '{"baseDir":"/custom"}' },
  { label: 'a server section', raw: '{"server":{"port":8080}}' },
  { label: 'shorthand auth users', raw: '{"server":{"auth":{"users":[{"alice":"secret"}]}}}' },
  { label: 'a plugin manager', raw: '{"pluginManager":{"dirs":"plugins"}}' },
  { label: 'a relative storage', raw: '{"storage":{"dir":"./storage"}}' },
]

test('reading a json configuration matches the oracle', () => {
  for (const testCase of configs) {
    const request = { raw: testCase.raw, baseDir: root, env }
    assertParity(`read ${testCase.label}`, runGo(request), runOracle(request))
  }
})

test('a read configuration is expanded and resolved', () => {
  const file = write('gallery.config.json', '{"sources":[{"dir":"~/Pictures"}]}')
  const request = { configFile: file, env }
  const oracle = runOracle(request)
  assert.equal(oracle.config.sources[0].dir, '/home/tester/Pictures')
  assert.equal(oracle.config.server.port, 3000)
  assertParity('read file', runGo(request), oracle)
})

const yamlConfigs = [
  { label: 'an empty document', raw: '{}\n' },
  { label: 'a source list', raw: 'sources:\n  - dir: ~/Pictures\n' },
  { label: 'sources as strings', raw: 'sources:\n  - /photos\n' },
  { label: 'a base directory', raw: 'baseDir: /custom\n' },
  { label: 'a server section', raw: 'server:\n  port: 8080\n' },
  { label: 'nested sections', raw: 'extractor:\n  stream:\n    concurrent: 4\n' },
  { label: 'a quoted value', raw: 'baseDir: "/quoted"\n' },
  { label: 'a boolean value', raw: 'server:\n  openBrowser: false\n' },
  { label: 'a list of scalars', raw: 'pluginManager:\n  dirs:\n    - a\n    - b\n' },
  { label: 'shorthand auth users', raw: 'server:\n  auth:\n    users:\n      - alice: secret\n' },
  { label: 'a comment', raw: '# a comment\nbaseDir: /custom\n' },
  { label: 'an anchor and alias', raw: 'defaults: &d\n  dir: /photos\nsources:\n  - <<: *d\n' },
  { label: 'a float', raw: 'extractor:\n  image:\n    previewQuality: 80.5\n' },
  { label: 'a null value', raw: 'baseDir: null\n' },
]

test('reading a yaml configuration matches the oracle', () => {
  for (const testCase of yamlConfigs) {
    const request = { raw: testCase.raw, yaml: true, baseDir: root, env }
    assertParity(`yaml ${testCase.label}`, runGo(request), runOracle(request))
  }
})

test('a yaml configuration expands like a json one', () => {
  const yamlRequest = { raw: 'sources:\n  - dir: ~/Pictures\n', yaml: true, baseDir: root, env }
  const jsonRequest = { raw: '{"sources":[{"dir":"~/Pictures"}]}', baseDir: root, env }
  const fromYaml = runOracle(yamlRequest)
  const fromJson = runOracle(jsonRequest)
  assert.deepEqual(fromYaml.config, fromJson.config)
  assertParity('yaml expansion', runGo(yamlRequest), fromYaml)
})

/** Verifies a one-field perturbation is rejected by the shared comparator. */
test('cli read parity comparator has teeth', () => {
  const request = { raw: '{}', baseDir: root, env }
  const expected = runOracle(request)
  const perturbed = structuredClone(expected)
  perturbed.config.baseDir = '/elsewhere'
  assert.throws(
    () => assertParity('perturbed read', perturbed, expected),
    /perturbed read parity mismatch/,
  )
})
