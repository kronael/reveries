import assert from 'node:assert/strict'
import { createHash } from 'node:crypto'
import { readFile } from 'node:fs/promises'
import { spawnSync } from 'node:child_process'
import test from 'node:test'

import { GalleryFileType } from '../../packages/common/dist/utils/GalleryFileType.js'
import { SemVer } from '../../packages/common/dist/utils/SemVer.js'

import { assertParity } from './compare.mjs'

const parityBinary = process.env.PARITY_BIN

function wireNumber(value) {
  if (Number.isNaN(value)) return 'NaN'
  if (value === Infinity) return 'Infinity'
  if (value === -Infinity) return '-Infinity'
  if (Object.is(value, -0)) return '-0'
  return value
}

function snapshotSemVer(version) {
  return {
    major: wireNumber(version.major),
    minor: wireNumber(version.minor),
    patch: wireNumber(version.patch),
    versionDepth: version.versionDepth,
    hasMinor: version.hasMinor(),
    hasPatch: version.hasPatch(),
    string: version.toString(),
  }
}

function snapshotGalleryFileType(fileType) {
  return {
    name: fileType.name,
    semVer: snapshotSemVer(fileType.semVer),
    minSemVer: snapshotSemVer(fileType.minSemVer),
    string: fileType.toString(),
  }
}

function oracleSemVer(request) {
  const version = new SemVer(request.version)
  if (request.operation === 'inspect') return snapshotSemVer(version)

  const other = new SemVer(request.other)
  return {
    gt: version.gt(other),
    ge: version.ge(other),
    compatible: version.isCompatible(other),
  }
}

function oracleGalleryFileType(request) {
  const fileType = new GalleryFileType(request.type, request.minVersion)
  if (request.operation === 'inspect')
    return snapshotGalleryFileType(fileType)
  if (request.operation === 'isFileType')
    return { valid: GalleryFileType.isFileType(request.candidate) }
  if (request.operation === 'compare') {
    const other = new GalleryFileType(
      request.otherType,
      request.otherMinVersion,
    )
    return { compatible: fileType.isCompatible(other) }
  }
  return { compatible: fileType.isCompatibleType(request.candidate) }
}

function runGo(component, request) {
  const result = spawnSync(parityBinary, [component], {
    encoding: 'utf8',
    input: JSON.stringify(request),
  })
  assert.equal(result.status, 0, result.stderr)
  return JSON.parse(result.stdout)
}

const zeroMinor = {
  major: 1,
  minor: 0,
  patch: 0,
  versionDepth: 2,
  hasMinor: true,
  hasPatch: false,
  string: '1.0',
}

const semVerInspections = [
  ['', { major: 0, minor: 0, patch: 0, versionDepth: 1, hasMinor: false, hasPatch: false, string: '0' }],
  ['\ufeff', { major: 0, minor: 0, patch: 0, versionDepth: 1, hasMinor: false, hasPatch: false, string: '0' }],
  ['1.0', zeroMinor],
  ['1.2.3.4', { major: 1, minor: 2, patch: 3, versionDepth: 4, hasMinor: true, hasPatch: true, string: '1.2.3' }],
  ['1..3', { major: 1, minor: 0, patch: 3, versionDepth: 3, hasMinor: true, hasPatch: true, string: '1.0.3' }],
  ['abc', { major: 'NaN', minor: 0, patch: 0, versionDepth: 1, hasMinor: false, hasPatch: false, string: 'NaN' }],
  ['Infinity.2', {
    major: 'Infinity', minor: 2, patch: 0, versionDepth: 2,
    hasMinor: true, hasPatch: false, string: 'Infinity.2',
  }],
  ['-Infinity.2', {
    major: '-Infinity', minor: 2, patch: 0, versionDepth: 2,
    hasMinor: true, hasPatch: false, string: '-Infinity.2',
  }],
  ['-0.-0.-0', { major: '-0', minor: 0, patch: 0, versionDepth: 3, hasMinor: true, hasPatch: true, string: '0.0.0' }],
  ['0x10.0b10.0o10', {
    major: 16, minor: 2, patch: 8, versionDepth: 3,
    hasMinor: true, hasPatch: true, string: '16.2.8',
  }],
  ['+0x10.1', { major: 'NaN', minor: 1, patch: 0, versionDepth: 2, hasMinor: true, hasPatch: false, string: 'NaN.1' }],
  ['1e309.2', {
    major: 'Infinity', minor: 2, patch: 0, versionDepth: 2,
    hasMinor: true, hasPatch: false, string: 'Infinity.2',
  }],
  ['1e20', {
    major: 100000000000000000000, minor: 0, patch: 0,
    versionDepth: 1, hasMinor: false, hasPatch: false,
    string: '100000000000000000000',
  }],
  ['1e21', { major: 1e21, minor: 0, patch: 0, versionDepth: 1, hasMinor: false, hasPatch: false, string: '1e+21' }],
  ['1_0.2', { major: 'NaN', minor: 2, patch: 0, versionDepth: 2, hasMinor: true, hasPatch: false, string: 'NaN.2' }],
  ['\u0085.2', { major: 'NaN', minor: 2, patch: 0, versionDepth: 2, hasMinor: true, hasPatch: false, string: 'NaN.2' }],
]

const semVerComparisons = [
  ['1', '1.0', { gt: true, ge: true, compatible: true }],
  ['1.0', '1', { gt: false, ge: true, compatible: true }],
  ['1.2', '1.2.0', { gt: true, ge: true, compatible: true }],
  ['1.2.0', '1.2', { gt: false, ge: true, compatible: true }],
  ['NaN', 'NaN', { gt: false, ge: false, compatible: false }],
  ['Infinity', 'Infinity', { gt: false, ge: true, compatible: true }],
  ['0', '-0', { gt: false, ge: true, compatible: true }],
  ['1.2.3.4', '1.2.3', { gt: false, ge: true, compatible: true }],
]

const fileTypeValidation = [
  [null, false],
  ['', false],
  ['database', true],
  ['database@1', true],
  ['database@1.2', true],
  ['database@1.2.3', true],
  ['database@1.2.3.4', false],
  ['database@', false],
  ['database@@1', false],
  ['data base@1', false],
  ['data_base/a-b@01', true],
  ['é@1', false],
  ['database@1\n', false],
  ['database@-1', false],
  ['/a@0', true],
]

/** Verifies the test imports the exact production output from the pinned oracle. */
test('production oracle is pinned', async () => {
  assert.equal(process.versions.node, '22.23.2')
  const files = [
    ['../../packages/common/dist/utils/SemVer.js', '2bd58731c6cb54321cf1476406fd2a9f5d256041e0b266eae3cf1152cecf5aba'],
    [
      '../../packages/common/dist/utils/GalleryFileType.js',
      '9cfb4fd8c7f839a449ac931db8a0ad1fb16b751b6d29aa94b75f1873b699a487',
    ],
  ]
  for (const [path, expected] of files) {
    const source = await readFile(new URL(path, import.meta.url))
    assert.equal(createHash('sha256').update(source).digest('hex'), expected)
  }
})

/** Verifies coercion, malformed input, rendering, and Go parity for SemVer. */
test('SemVer production differential', () => {
  assert.ok(parityBinary)
  for (const [version, expected] of semVerInspections) {
    const request = { operation: 'inspect', version }
    const oracle = oracleSemVer(request)
    assertParity(`SemVer golden ${JSON.stringify(version)}`, oracle, expected)
    assertParity(`SemVer Go ${JSON.stringify(version)}`, runGo('common.semver', request), oracle)
  }
  for (const [version, other, expected] of semVerComparisons) {
    const request = { operation: 'compare', version, other }
    const oracle = oracleSemVer(request)
    assertParity(`SemVer compare golden ${version}/${other}`, oracle, expected)
    assertParity(`SemVer compare Go ${version}/${other}`, runGo('common.semver', request), oracle)
  }
})

/** Verifies validation executes the production regular expression and matches Go. */
test('GalleryFileType validation differential', () => {
  for (const [candidate, valid] of fileTypeValidation) {
    const request = { operation: 'isFileType', type: '', candidate }
    const oracle = oracleGalleryFileType(request)
    assertParity(`file type golden ${JSON.stringify(candidate)}`, oracle, { valid })
    assertParity(`file type Go ${JSON.stringify(candidate)}`, runGo('common.gallery-file-type', request), oracle)
  }
})

/** Verifies split, defaults, minimum versions, and compatibility use real classes. */
test('GalleryFileType construction and compatibility differential', () => {
  const inspections = [
    [{ operation: 'inspect', type: 'database' }, {
      name: 'database',
      semVer: zeroMinor,
      minSemVer: {
        major: 1, minor: 0, patch: 0, versionDepth: 3,
        hasMinor: true, hasPatch: true, string: '1.0.0',
      },
      string: 'database@1.0',
    }],
    [{ operation: 'inspect', type: 'database@1@ignored' }, {
      name: 'database',
      semVer: {
        major: 1, minor: 0, patch: 0, versionDepth: 1,
        hasMinor: false, hasPatch: false, string: '1',
      },
      minSemVer: {
        major: 1, minor: 0, patch: 0, versionDepth: 3,
        hasMinor: true, hasPatch: true, string: '1.0.0',
      },
      string: 'database@1',
    }],
    [{ operation: 'inspect', type: 'database@abc' }, {
      name: 'database',
      semVer: {
        major: 'NaN', minor: 0, patch: 0, versionDepth: 1,
        hasMinor: false, hasPatch: false, string: 'NaN',
      },
      minSemVer: {
        major: 'NaN', minor: 0, patch: 0, versionDepth: 3,
        hasMinor: true, hasPatch: true, string: 'NaN.0.0',
      },
      string: 'database@NaN',
    }],
  ]
  for (const [request, expected] of inspections) {
    const oracle = oracleGalleryFileType(request)
    assertParity(`file type inspect golden ${request.type}`, oracle, expected)
    assertParity(`file type inspect Go ${request.type}`, runGo('common.gallery-file-type', request), oracle)
  }

  const comparisons = [
    [{ operation: 'compare', type: 'database@2.1', otherType: 'database@1.1' }, false],
    [{ operation: 'compare', type: 'database@2.1', minVersion: '1.0.0', otherType: 'database@1.1' }, true],
    [{ operation: 'compare', type: 'database@2.1', minVersion: '1.2.0', otherType: 'database@1.1' }, false],
    [{ operation: 'compatibleType', type: 'database@1.3', candidate: 'database@1.3.3' }, true],
    [{ operation: 'compatibleType', type: 'database@1.3', candidate: 'database@1.4' }, false],
    [{ operation: 'compatibleType', type: 'database@1.3', candidate: 'database@abc' }, false],
  ]
  for (const [request, compatible] of comparisons) {
    const oracle = oracleGalleryFileType(request)
    assertParity(`file type compatibility golden ${JSON.stringify(request)}`, oracle, { compatible })
    assertParity(
      `file type compatibility Go ${JSON.stringify(request)}`,
      runGo('common.gallery-file-type', request),
      oracle,
    )
  }
})

test('toFixed matches the oracle', () => {
  const values = [
    0, -0, 1, -1, 0.5, -0.5, 0.75, 0.85, 1.005, 2.675, 48.1234567891,
    -11.5, 1e-7, -4e-8, -1e-9, 123456.789, -123456.789, 1 / 3, -1 / 3,
    0.1 + 0.2, 9007199254740993, 1e20, -1e20, 0.0000001, 12.34999999999,
  ]
  const digits = [0, 1, 2, 7]
  const requests = []
  for (const value of values) {
    for (const digit of digits) requests.push({ value, digits: digit })
  }

  const expected = requests.map(({ value, digits }) => value.toFixed(digits))
  const result = spawnSync(parityBinary, ['common.tofixed'], {
    input: JSON.stringify(requests),
    maxBuffer: 16 * 1024 * 1024,
  })
  if (result.status !== 0) {
    throw new Error(`parity binary failed: ${result.stderr.toString()}`)
  }
  assertParity('toFixed', JSON.parse(result.stdout.toString()), expected)
})

/** Verifies a one-field perturbation is rejected by the shared comparator. */
test('parity comparator has teeth', () => {
  const expected = oracleSemVer({ operation: 'inspect', version: '1.2' })
  const perturbed = structuredClone(expected)
  perturbed.minor = 3
  assert.throws(
    () => assertParity('perturbed SemVer', perturbed, expected),
    /perturbed SemVer parity mismatch/,
  )
})
