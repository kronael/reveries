import assert from 'node:assert/strict'
import { createHash } from 'node:crypto'
import { readFile } from 'node:fs/promises'
import { spawnSync } from 'node:child_process'
import test from 'node:test'

import {
  fileTypes,
  getFileTypeByExtension,
} from '../../packages/common/dist/fs/file-types.js'
import { sha1Hex } from '../../packages/common/dist/fs/sha1-hex.js'
import {
  getSidecarsByFilename,
  groupSidecarFiles,
  mapName2Sidecars,
  ungroupSidecarFiles,
} from '../../packages/common/dist/fs/sidecars.js'

import { assertParity } from './compare.mjs'

const parityBinary = process.env.PARITY_BIN

function runGo(request) {
  const result = spawnSync(parityBinary, ['common.filesystem'], {
    encoding: 'utf8',
    input: JSON.stringify(request),
  })
  assert.equal(result.status, 0, result.stderr)
  return JSON.parse(result.stdout)
}

function ids(entries) {
  return entries.map(entry => entry.id)
}

function snapshot(entry) {
  const result = {
    id: entry.id,
    filename: entry.filename,
    size: entry.size,
  }
  if (Object.hasOwn(entry, 'sidecars')) {
    result.sidecars = entry.sidecars.map(snapshot)
  }
  return result
}

function oracleMap(request) {
  const entries = structuredClone(request.entries)
  try {
    const groups = mapName2Sidecars(entries)
    return {
      input: ids(entries),
      keys: Object.keys(groups),
      groups: Object.entries(groups).map(([name, group]) => ({
        name,
        ids: ids(group),
      })),
    }
  } catch (error) {
    assert.equal(error.name, 'TypeError')
    return { error: error.name }
  }
}

function oracleGroup(request) {
  const entries = structuredClone(request.entries)
  try {
    const groups = groupSidecarFiles(entries)
    return {
      input: ids(entries),
      groups: groups.map(snapshot),
    }
  } catch (error) {
    assert.equal(error.name, 'TypeError')
    return { error: error.name }
  }
}

function oracleLookup(request) {
  const entries = structuredClone(request.entries)
  try {
    const groups = mapName2Sidecars(entries)
    const first = getSidecarsByFilename(groups, request.lookup)
    const second = getSidecarsByFilename(groups, request.lookup)
    if (first && !Array.isArray(first)) throw new TypeError('non-array group')
    return {
      found: Boolean(first),
      ids: first ? ids(first) : [],
      sameList: Boolean(first) && first === second,
    }
  } catch (error) {
    assert.equal(error.name, 'TypeError')
    return { error: error.name }
  }
}

function oracleUngroup(request) {
  const entry = structuredClone(request.entry)
  const alias = entry.sidecars
  const output = ungroupSidecarFiles(entry)
  return {
    output: ids(output),
    entry: snapshot(entry),
    alias: ids(alias),
  }
}

const normalEntries = [
  { id: 'plain', filename: 'IMG.xmp', size: 2 },
  { id: 'image', filename: 'IMG.jpg', size: 100 },
  { id: 'nested', filename: 'IMG.jpg.xmp', size: 3 },
]

/** Verifies the oracle is the exact production build under the pinned runtime. */
test('filesystem common production oracle is pinned', async () => {
  assert.equal(process.versions.node, '22.23.2')
  assert.equal(process.env.TZ, 'UTC')
  assert.equal(process.env.LANG, 'C.UTF-8')
  assert.equal(process.env.NODE_OPTIONS, '')
  const files = [
    ['fs/file-types.js', '4d08ca1a753877e4f574959b329d27b921a011f2143a0e5f73c8a5ef45abdf9f'],
    ['fs/sidecars.js', '05a9fb23db90100e86cea5a9ae8065ccf58eeddb700bc0f19fbc7b0bd0b7d280'],
    ['fs/sha1-hex.js', '9c7c4185f2846d3ea3417e0adb54e2899263dc43f0324390d40142f7c61883d9'],
  ]
  for (const [path, expected] of files) {
    const source = await readFile(
      new URL(`../../packages/common/dist/${path}`, import.meta.url),
    )
    assert.equal(createHash('sha256').update(source).digest('hex'), expected)
  }
})

/** Verifies catalog order, overlap precedence, suffix grammar, and casing. */
test('file type production differential', () => {
  const catalog = Object.entries(fileTypes).map(([type, extensions]) => ({
    type,
    extensions,
  }))
  assert.deepEqual(catalog.map(entry => entry.type), [
    'image', 'binImage', 'rawImage', 'video', 'sound', 'gps',
    'text', 'meta', 'document', 'archive', 'bin',
  ])
  assertParity('file type catalog Go', runGo({ operation: 'catalog' }), {
    catalog,
  })

  const cases = [
    ['a.jpg', 'image'], ['A.JPEG', 'image'], ['a.txt', 'text'],
    ['a.md', 'text'], ['a.thm', 'image'], ['a.xmp', 'meta'],
    ['a.gz', 'archive'], ['.jpg', 'image'],
    ['dir.name/file.CR3', 'rawImage'], ['C:\\dir\\x.MP4', 'video'],
    ['x.tar.gz', 'archive'], ['a.jpg?x', 'unknown'],
    ['a.abcde', 'unknown'], ['a.éé', 'unknown'], ['a._x', 'unknown'],
    ['x.', 'unknown'], ['x', 'unknown'],
  ]
  for (const [filename, expected] of cases) {
    const oracle = { type: getFileTypeByExtension(filename) }
    assertParity(`file type golden ${filename}`, oracle, { type: expected })
    assertParity(
      `file type Go ${filename}`,
      runGo({ operation: 'fileType', filename }),
      oracle,
    )
  }
})

/** Verifies SHA-1 UTF-8 encoding, including a lone UTF-16 surrogate. */
test('SHA1Hex production differential', () => {
  const cases = [
    [{ value: '' }, '', 'da39a3ee5e6b4b0d3255bfef95601890afd80709'],
    [{ value: 'HomeGallery' }, 'HomeGallery', '6f0cb378270c4aad9772e77e9f742e28624b94a6'],
    [{ value: 'idx:dir' }, 'idx:dir', '65dc80f1b736aaf13b0c6af63b410415bef1e3a3'],
    [{ value: 'ä/🌌' }, 'ä/🌌', '70b625cf31071d6146efa457e8c30f55ecd985f7'],
    [{ units: [0xd800] }, String.fromCharCode(0xd800),
      '9bdb77276c1852e1fb067820472812fcf6084024'],
  ]
  for (const [request, value, expected] of cases) {
    const oracle = { hash: sha1Hex(value) }
    assertParity(`SHA1Hex golden ${JSON.stringify(request)}`, oracle, {
      hash: expected,
    })
    assertParity(
      `SHA1Hex Go ${JSON.stringify(request)}`,
      runGo({ operation: 'sha1', ...request }),
      oracle,
    )
  }
})

/** Verifies mutation, equal-size reversal, and JavaScript object-key order. */
test('sidecar map production differential', () => {
  const requests = [
    { operation: 'map', entries: normalEntries },
    { operation: 'map', entries: [
      { id: 'A', filename: 'A.jpg', size: 10 },
      { id: 'B', filename: 'B.jpg', size: 10 },
      { id: 'C', filename: 'C.jpg', size: 10 },
    ] },
    { operation: 'map', entries: [
      { id: 'ten', filename: '10.jpg', size: 30 },
      { id: 'two', filename: '2.jpg', size: 20 },
      { id: 'a', filename: 'a.jpg', size: 10 },
    ] },
    { operation: 'map', entries: [
      { id: 'dot', filename: '.xmp', size: 40 },
      { id: 'trailing', filename: 'name.', size: 30 },
      { id: 'name', filename: 'name', size: 20 },
      { id: 'windows', filename: 'win\\pic.jpg', size: 10 },
    ] },
  ]
  const goldens = [
    { input: ['image', 'nested', 'plain'], keys: ['IMG'], groups: [
      { name: 'IMG', ids: ['image', 'nested', 'plain'] },
    ] },
    { input: ['C', 'B', 'A'], keys: ['C', 'B', 'A'], groups: [
      { name: 'C', ids: ['C'] }, { name: 'B', ids: ['B'] },
      { name: 'A', ids: ['A'] },
    ] },
    { input: ['ten', 'two', 'a'], keys: ['2', '10', 'a'], groups: [
      { name: '2', ids: ['two'] }, { name: '10', ids: ['ten'] },
      { name: 'a', ids: ['a'] },
    ] },
    { input: ['dot', 'trailing', 'name', 'windows'],
      keys: ['.xmp', 'name', 'pic'], groups: [
        { name: '.xmp', ids: ['dot'] },
        { name: 'name', ids: ['trailing', 'name'] },
        { name: 'pic', ids: ['windows'] },
      ] },
  ]
  requests.forEach((request, index) => {
    const oracle = oracleMap(request)
    assertParity(`sidecar map golden ${index}`, oracle, goldens[index])
    assertParity(`sidecar map Go ${index}`, runGo(request), oracle)
  })
})

/** Verifies grouping, UTF-16 filename order, and largest-file selection. */
test('sidecar group production differential', () => {
  const requests = [
    { operation: 'group', entries: normalEntries },
    { operation: 'group', entries: [
      { id: 'main', filename: 'IMG.jpg', size: 1 },
      { id: 'large', filename: 'IMG.jpg.xmp', size: 2 },
    ] },
    { operation: 'group', entries: [
      { id: 'unicode-high', filename: '｡.jpg', size: 30 },
      { id: 'astral', filename: '𐀀.jpg', size: 20 },
      { id: 'ascii', filename: 'z.jpg', size: 10 },
    ] },
  ]
  const normal = oracleGroup(requests[0])
  assertParity('sidecar normal grouped IDs', normal.groups.map(entry => entry.id),
    ['image'])
  assertParity('sidecar normal input mutation', normal.input,
    ['image', 'nested', 'plain'])
  assertParity('sidecar larger sidecar remains separate',
    oracleGroup(requests[1]).groups.map(entry => entry.id), ['main', 'large'])
  assertParity('sidecar UTF-16 order',
    oracleGroup(requests[2]).groups.map(entry => entry.id),
    ['ascii', 'astral', 'unicode-high'])
  for (const [index, request] of requests.entries()) {
    assertParity(`sidecar group Go ${index}`, runGo(request), oracleGroup(request))
  }
})

/** Verifies lookup aliases, shared list identity, misses, and loud hazards. */
test('sidecar lookup and prototype production differential', () => {
  for (const lookup of ['IMG.jpg', 'IMG.jpg.xmp', 'IMG.xmp', 'IMG']) {
    const request = { operation: 'lookup', entries: normalEntries, lookup }
    assertParity(`sidecar lookup Go ${lookup}`, runGo(request), oracleLookup(request))
  }
  for (const property of ['__proto__', 'constructor', 'toString']) {
    const request = { operation: 'map', entries: [
      { id: property, filename: `${property}.jpg`, size: 1 },
    ] }
    const oracle = oracleMap(request)
    assertParity(`prototype golden ${property}`, oracle, { error: 'TypeError' })
    assertParity(`prototype Go ${property}`, runGo(request), oracle)
  }
  const request = {
    operation: 'lookup',
    entries: [{ id: 'ordinary', filename: 'ordinary.jpg', size: 1 }],
    lookup: 'constructor.jpg',
  }
  assertParity('prototype lookup boundary Go', runGo(request), oracleLookup(request))
})

/** Verifies ungroup order and in-place clearing of the aliased sidecar list. */
test('sidecar ungroup production differential', () => {
  const request = {
    operation: 'ungroup',
    entry: {
      id: 'primary',
      filename: 'IMG.jpg',
      size: 100,
      sidecars: [
        { id: 'plain', filename: 'IMG.xmp', size: 2 },
        { id: 'nested', filename: 'IMG.jpg.xmp', size: 3 },
      ],
    },
  }
  const oracle = oracleUngroup(request)
  assertParity('sidecar ungroup golden', oracle, {
    output: ['primary', 'nested', 'plain'],
    entry: { id: 'primary', filename: 'IMG.jpg', size: 100, sidecars: [] },
    alias: [],
  })
  assertParity('sidecar ungroup Go', runGo(request), oracle)
})

/** Verifies the shared comparator rejects a filesystem-output perturbation. */
test('filesystem parity comparator has teeth', () => {
  assert.throws(
    () => assertParity('perturbed file type', { type: 'image' },
      { type: 'video' }),
    /perturbed file type parity mismatch/,
  )
})
