import assert from 'node:assert/strict'
import { spawnSync } from 'node:child_process'
import { mkdtempSync, mkdirSync, writeFileSync, rmSync } from 'node:fs'
import { tmpdir } from 'node:os'
import path from 'node:path'
import test from 'node:test'

import { assertParity } from './compare.mjs'

const parityBinary = process.env.PARITY_BIN
const oracleScript = new URL('./cli_find_oracle.mjs', import.meta.url).pathname

/**
 * The oracle reads the working and home directories from its process, so each
 * case runs a fresh child with those set.
 */
function runOracle(scenario) {
  const result = spawnSync(process.execPath, [oracleScript], {
    input: '{}',
    stdio: ['pipe', 'pipe', 'pipe', 'pipe'],
    cwd: scenario.workingDir,
    env: {
      ...process.env,
      HOME: scenario.homeDir,
      ...(scenario.configFile ? { GALLERY_CONFIG: scenario.configFile } : { GALLERY_CONFIG: '' }),
      ...(scenario.configDir ? { GALLERY_CONFIG_DIR: scenario.configDir } : { GALLERY_CONFIG_DIR: '' }),
    },
  })
  if (result.status !== 0) {
    throw new Error(`cli find oracle failed: ${result.stderr?.toString()}`)
  }
  return JSON.parse(result.output[3].toString())
}

function runGo(scenario, existing) {
  const request = {
    configFile: scenario.configFile ?? '',
    configDir: scenario.configDir ?? '',
    workingDir: scenario.workingDir,
    galleryDir: path.dirname(oracleScript),
    homeDir: scenario.homeDir,
    existing,
  }
  const result = spawnSync(parityBinary, ['cli.find-config'], {
    input: JSON.stringify(request),
    maxBuffer: 16 * 1024 * 1024,
  })
  if (result.status !== 0) {
    throw new Error(`parity binary failed: ${result.stderr.toString()}`)
  }
  return JSON.parse(result.stdout.toString())
}

const root = mkdtempSync(path.join(tmpdir(), 'find-parity-'))
const home = path.join(root, 'home')
const work = path.join(root, 'work')
const configDir = path.join(root, 'configured')
mkdirSync(path.join(home, '.config', 'home-gallery'), { recursive: true })
mkdirSync(work, { recursive: true })
mkdirSync(configDir, { recursive: true })

const write = file => {
  writeFileSync(file, 'sources: []\n', 'utf-8')
  return file
}

const candidates = [
  path.join(work, 'gallery.config.yml'),
  path.join(work, 'gallery.config.json'),
  path.join(home, '.config', 'home-gallery', 'gallery.config.yml'),
  path.join(home, '.gallery.config.yml'),
  path.join(configDir, 'gallery.config.yml'),
]

const cases = [
  {
    label: 'the working directory wins over the home directory',
    files: [
      path.join(work, 'gallery.config.yml'),
      path.join(home, '.config', 'home-gallery', 'gallery.config.yml'),
    ],
  },
  {
    label: 'yaml wins over json in the same directory',
    files: [path.join(work, 'gallery.config.json'), path.join(work, 'gallery.config.yml')],
  },
  {
    label: 'json is found when there is no yaml',
    files: [path.join(work, 'gallery.config.json')],
  },
  {
    label: 'the default configuration directory is searched',
    files: [path.join(home, '.config', 'home-gallery', 'gallery.config.yml')],
  },
  {
    label: 'a hidden file in the home directory is searched last',
    files: [path.join(home, '.gallery.config.yml')],
  },
  {
    label: 'the configured directory wins over the working directory',
    configDir,
    files: [path.join(configDir, 'gallery.config.yml'), path.join(work, 'gallery.config.yml')],
  },
]

test('the configuration lookup order matches the oracle', () => {
  for (const testCase of cases) {
    // Each case starts from an empty tree so only its own files exist.
    for (const file of candidates) {
      rmSync(file, { force: true })
    }

    const existing = testCase.files.map(write)
    const scenario = { workingDir: work, homeDir: home, configDir: testCase.configDir }
    const oracle = runOracle(scenario)
    const go = runGo(scenario, existing)

    assert.equal(
      go.found,
      oracle.found,
      `${testCase.label}: go found ${go.found}, oracle found ${oracle.found}`,
    )
  }
})

test('a configured file wins outright', () => {
  const configured = write(path.join(root, 'explicit.yml'))
  const scenario = { workingDir: work, homeDir: home, configFile: configured }
  const oracle = runOracle(scenario)
  assert.equal(oracle.found, configured)
  assert.equal(runGo(scenario, [configured]).found, configured)
})

/** Verifies a one-field perturbation is rejected by the shared comparator. */
test('cli find parity comparator has teeth', () => {
  const expected = { found: '/a/gallery.config.yml' }
  const perturbed = { found: '/b/gallery.config.yml' }
  assert.throws(
    () => assertParity('perturbed find', perturbed, expected),
    /perturbed find parity mismatch/,
  )
})
