import assert from 'node:assert/strict'
import { spawnSync } from 'node:child_process'
import { createHash } from 'node:crypto'
import fs from 'node:fs/promises'
import path from 'node:path'
import test from 'node:test'
import { promisify } from 'node:util'
import zlib from 'node:zlib'

import {
  getEntryFilesCacheFilename,
  getEntryFilesCacheKey,
  getMediaCacheFilename,
  getMediaCacheId,
  getStoragePaths,
  purgeOrphanFiles,
  readEntryFiles,
  updateEntryFilesCache,
  updateMediaCache,
  writeStorageFile,
} from '../../packages/storage/dist/index.js'
import { getEntryFilesCacheId } from '../../packages/storage/dist/entry-files-cache-file.js'
import { getMediaCacheKey } from '../../packages/storage/dist/media-cache-file.js'
import { getMetaKeyName } from '../../packages/storage/dist/meta-file-key.js'

import { assertParity } from './compare.mjs'

const parityBinary = process.env.PARITY_BIN
const fixedTime = '2026-08-02T03:04:05.678Z'
const gunzip = promisify(zlib.gunzip)

class FixedDate extends Date {
  constructor(...args) {
    super(...(args.length ? args : [fixedTime]))
  }

  static now() {
    return Date.parse(fixedTime)
  }
}

globalThis.Date = FixedDate

function runGo(request) {
  const result = spawnSync(parityBinary, ['storage.contracts'], {
    encoding: 'utf8',
    input: JSON.stringify(request),
  })
  assert.equal(result.status, 0, result.stderr)
  return JSON.parse(result.stdout)
}

function runGoFailure(request) {
  return spawnSync(parityBinary, ['storage.contracts'], {
    encoding: 'utf8',
    input: JSON.stringify(request),
  })
}

function callback(fn, ...args) {
  return new Promise((resolve, reject) => {
    fn(...args, (error, value) => error ? reject(error) : resolve(value))
  })
}

async function cacheSnapshot(root, cacheFilename, result) {
  const filename = path.join(root, cacheFilename)
  try {
    const compressed = await fs.readFile(filename)
    return {
      exists: true,
      resultJSON: JSON.stringify(result),
      fileJSON: (await gunzip(compressed)).toString(),
      gzipHeader: compressed.subarray(0, 10).toString('hex'),
    }
  } catch (error) {
    if (error.code !== 'ENOENT') throw error
    return { exists: false, resultJSON: JSON.stringify(result) }
  }
}

let treeSerial = 0

class TrackedTree {
  static async create(label) {
    const parent = path.resolve('tmp')
    await fs.mkdir(parent).catch(error => {
      if (error.code !== 'EEXIST') throw error
    })
    const root = path.join(parent, `storage-${process.pid}-${treeSerial++}-${label}`)
    await fs.mkdir(root)
    return new TrackedTree(root)
  }

  constructor(root) {
    this.root = root
    this.files = new Set()
    this.directories = new Set([root])
  }

  async mkdir(relative) {
    const parts = relative.split('/').filter(Boolean)
    let current = this.root
    for (const part of parts) {
      current = path.join(current, part)
      await fs.mkdir(current).catch(error => {
        if (error.code !== 'EEXIST') throw error
      })
      this.directories.add(current)
    }
    return current
  }

  async write(relative, data) {
    await this.mkdir(path.dirname(relative))
    const filename = path.join(this.root, relative)
    await fs.writeFile(filename, data)
    this.files.add(filename)
    return filename
  }

  expect(relative) {
    const filename = path.join(this.root, relative)
    this.files.add(filename)
    let current = path.dirname(filename)
    while (current !== this.root && current.startsWith(this.root + path.sep)) {
      this.directories.add(current)
      current = path.dirname(current)
    }
    return filename
  }

  async cleanup() {
    for (const filename of this.files) {
      await fs.unlink(filename).catch(error => {
        if (error.code !== 'ENOENT') throw error
      })
    }
    const directories = [...this.directories]
      .sort((left, right) => right.length - left.length)
    for (const directory of directories) {
      await fs.rmdir(directory).catch(error => {
        if (error.code !== 'ENOENT') throw error
      })
    }
  }
}

async function listFiles(root, directory = '') {
  const result = []
  const entries = await fs.readdir(path.join(root, directory), {
    withFileTypes: true,
  })
  for (const entry of entries) {
    const relative = path.posix.join(directory, entry.name)
    if (entry.isDirectory()) result.push(...await listFiles(root, relative))
    else result.push(relative)
  }
  return result.sort()
}

test('storage production oracle is pinned', async () => {
  assert.equal(process.versions.node, '22.23.2')
  assert.equal(process.env.TZ, 'UTC')
  assert.equal(process.env.LANG, 'C.UTF-8')
  assert.equal(process.env.NODE_OPTIONS, '')
  const files = [
    ['entry-files-cache-file.js', '1be6fbc1e869712d24d960ac2fbbcb3fe2df615e1ea3d9c6bd1ced034aa0b1d4'],
    ['entry-files-cache.js', 'b4627ae0ae0fe83a3563dc26df54c64f6fac792dc53b0705e34f1499b21b0f16'],
    ['index.js', '4be7fe7c4f014b05727f7b49e2a9cf55184bbc65bba01eb9996a372be151e02d'],
    ['media-cache-file.js', 'f2215de8ec373c626a2e859d80061cb0a343cf09b7c56050354bb09b33a3de32'],
    ['media-cache.js', 'b1ffc0f00a2dbe0de9f0c47c39f3416e386d712aa62dd0ab832428ec82ca9919'],
    ['meta-file-key.js', '2f185a64ca2058f2bd93ed5fed60aa45364a289c685168a72bc15770d00b0f34'],
    ['purge-orphan-files.js', 'dc6e3a5eb8ff1afa38a7c8ed245d331cf90984881047432bdab52432f5704d8f'],
    ['read-entry-files-cached.js', '50691993fe917eaab6e4e17b9f957ac3879464301ebed8f4a88352dd88675d4f'],
    ['read-entry-files.js', '33b941a25e4d579a21f249b925efaf51d0e6e047ed47955dbc5a740c17b60903'],
    ['read-storage-file.js', 'ef4911d1010f1e81e7092fcc4f1c9df69362a927221c4472a6105ff5891bb76d'],
    ['storage-path.js', '8f0dbb8313babef57f2b9a8f8e4932b58d1cd60d41257fe46d3fa42dfa9c28cb'],
    ['write-storage-file.js', 'e1ba62b8134113fb1197d02de7b1b6960d532c138c71afc16e56e573875a9c2b'],
  ]
  for (const [name, expected] of files) {
    const source = await fs.readFile(
      new URL(`../../packages/storage/dist/${name}`, import.meta.url),
    )
    assert.equal(createHash('sha256').update(source).digest('hex'), expected)
  }
})

test('storage paths and cache names production differential', () => {
  for (const value of ['', 'a', 'abc', 'abcdef', '/abc', '🌌abc', 'a/b/c']) {
    assertParity(`storage path ${value}`,
      runGo({ operation: 'path', value }), getStoragePaths(value))
  }
  for (const value of [
    '', '/', 'foo', 'abc-preview-image.json',
    'ef/84/abcd-foo-bar.json', 'ABC-foo.JSON',
    'deadbeef-.json', 'a-b-c.json.gz', '\\win\\ab-meta.json',
  ]) {
    assertParity(`metadata key ${value}`,
      runGo({ operation: 'metaKey', value }), { name: getMetaKeyName(value) })
  }
  const entry = { indexName: 'idx', filename: 'dir/photo.jpg' }
  assertParity('entry cache name', runGo({ operation: 'entryCacheName', entry }), {
    key: getEntryFilesCacheKey(entry),
    id: getEntryFilesCacheId(entry),
    filename: getEntryFilesCacheFilename(entry),
  })
  for (const media of [
    { files: [{ indexName: 'idx', filename: 'dir/photo.jpg' }] },
    { files: [{ filename: 'dir/photo.jpg' }] },
    { files: [] },
  ]) {
    let oracle
    try {
      oracle = {
        key: getMediaCacheKey(media),
        id: getMediaCacheId(media),
        filename: getMediaCacheFilename(media),
      }
    } catch (error) {
      assert.equal(error.name, 'TypeError')
      oracle = { error: 'TypeError' }
    }
    assertParity('media cache name',
      runGo({ operation: 'mediaCacheName', media: [media] }), oracle)
  }
})

test('entry cache production differential', async t => {
  const nodeTree = await TrackedTree.create('entry-node')
  const goTree = await TrackedTree.create('entry-go')
  t.after(async () => {
    await nodeTree.cleanup()
    await goTree.cleanup()
  })
  const cacheFilename = 'entry.cache'
  const entries = [
    {
      indexName: 'idx', filename: 'photos/a.jpg',
      sha1sum: 'aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa',
      files: ['aa/aa/x.json'], meta: { z: 1, a: 'x' },
    },
    {
      indexName: 'idx', filename: 'photos/b.jpg',
      sha1sum: 'bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb',
      files: [], meta: {},
    },
  ]
  const result = await callback(
    updateEntryFilesCache,
    path.join(nodeTree.root, cacheFilename),
    entries,
  )
  nodeTree.expect(cacheFilename)
  goTree.expect(cacheFilename)
  const oracle = await cacheSnapshot(nodeTree.root, cacheFilename, result)
  assertParity('entry cache update', runGo({
    operation: 'entryCacheUpdate', storageDir: goTree.root,
    cacheFilename, entries, fixedTime,
  }), oracle)

  const emptyNode = await TrackedTree.create('entry-empty-node')
  const emptyGo = await TrackedTree.create('entry-empty-go')
  t.after(async () => {
    await emptyNode.cleanup()
    await emptyGo.cleanup()
  })
  const emptyResult = await callback(
    updateEntryFilesCache,
    path.join(emptyNode.root, cacheFilename),
    [],
  )
  assertParity('empty entry cache update', runGo({
    operation: 'entryCacheUpdate', storageDir: emptyGo.root,
    cacheFilename, entries: [], fixedTime,
  }), await cacheSnapshot(emptyNode.root, cacheFilename, emptyResult))
})

test('media cache production differential', async t => {
  const nodeTree = await TrackedTree.create('media-node')
  const goTree = await TrackedTree.create('media-go')
  t.after(async () => {
    await nodeTree.cleanup()
    await goTree.cleanup()
  })
  const cacheFilename = 'media.cache'
  const media = [{
    id: 'm1',
    files: [{ index: 'idx', indexName: 'idx', filename: 'dir/a.jpg' }],
    z: 1,
    a: 2,
  }]
  const result = await callback(
    updateMediaCache, nodeTree.root, cacheFilename, media,
  )
  nodeTree.expect(cacheFilename)
  goTree.expect(cacheFilename)
  assertParity('media cache update', runGo({
    operation: 'mediaCacheUpdate', storageDir: goTree.root,
    cacheFilename, media, fixedTime,
  }), await cacheSnapshot(nodeTree.root, cacheFilename, result))
})

test('storage write and entry discovery production differential', async t => {
  const nodeTree = await TrackedTree.create('files-node')
  const goTree = await TrackedTree.create('files-go')
  t.after(async () => {
    await nodeTree.cleanup()
    await goTree.cleanup()
  })
  const sha1sum = 'aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa'
  const storagePaths = getStoragePaths(sha1sum)
  const writes = [
    {
      filename: path.posix.join(
        storagePaths.dir, `${storagePaths.prefix}-preview-image.json`,
      ),
      data: [...Buffer.from('{"width":42,"label":"café"}')],
    },
    {
      filename: path.posix.join(
        storagePaths.dir, `${storagePaths.prefix}-preview.jpg`,
      ),
      data: [0, 255, 66],
    },
  ]
  const entry = {
    indexName: 'idx', filename: 'photos/a.jpg', sha1sum,
    files: [], meta: {},
  }
  const oracleEntry = structuredClone(entry)
  for (const write of writes) {
    await callback(
      writeStorageFile,
      oracleEntry,
      nodeTree.root,
      write.filename,
      Buffer.from(write.data),
    )
    nodeTree.expect(write.filename)
    goTree.expect(write.filename)
  }
  const discovered = await callback(readEntryFiles, oracleEntry, nodeTree.root)
  assertParity('storage write/read', runGo({
    operation: 'writeRead', storageDir: goTree.root,
    entry, writes,
  }), { entry: oracleEntry, discovered })
})

test('corrupt metadata safety divergence is explicit', async t => {
  const nodeTree = await TrackedTree.create('corrupt-node')
  const goTree = await TrackedTree.create('corrupt-go')
  t.after(async () => {
    await nodeTree.cleanup()
    await goTree.cleanup()
  })
  const sha1sum = 'cccccccccccccccccccccccccccccccccccccccc'
  const storagePaths = getStoragePaths(sha1sum)
  const filename = path.posix.join(
    storagePaths.dir, `${storagePaths.prefix}-bad.json`,
  )
  await nodeTree.write(filename, '{"broken":')
  await goTree.write(filename, '{"broken":')
  const entry = { sha1sum }
  const oracle = await callback(readEntryFiles, entry, nodeTree.root)
  assert.deepEqual(oracle, { files: [filename], meta: {} })
  const result = runGoFailure({
    operation: 'readEntryFiles', storageDir: goTree.root, entry,
  })
  assert.equal(result.status, 1)
  assert.match(result.stderr, /Failed: parse metadata/)
})

async function setupPurgeTree(label) {
  const tree = await TrackedTree.create(label)
  await tree.mkdir('storage')
  const storageRoot = path.join(tree.root, 'storage')
  const databaseID = 'aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa'
  const orphanID = 'bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb'
  const indexID = 'cccccccccccccccccccccccccccccccccccccccc'
  const database = {
    data: [{ files: [{
      id: databaseID, index: 'idx', filename: 'photos/a.jpg',
    }] }],
  }
  const index = { data: [{ sha1sum: indexID }, { sha1sum: '' }] }
  const databaseFile = await tree.write(
    'database.json.gz', zlib.gzipSync(Buffer.from(JSON.stringify(database))),
  )
  const indexFile = await tree.write(
    'index.json.gz', zlib.gzipSync(Buffer.from(JSON.stringify(index))),
  )
  const writeID = async (id, suffix, data) => {
    const storagePaths = getStoragePaths(id)
    return tree.write(path.posix.join(
      'storage', storagePaths.dir, `${storagePaths.prefix}-${suffix}`,
    ), data)
  }
  await writeID(databaseID, 'preview.jpg', 'valid')
  await writeID(orphanID, 'preview.jpg', 'orphan')
  await writeID(indexID, 'preview.jpg', 'index')
  const cacheID = getEntryFilesCacheId({
    indexName: 'idx', filename: 'photos/a.jpg',
  })
  await writeID(cacheID, 'meta.cache', 'entry-cache')
  await writeID(cacheID, 'media.cache', 'media-cache')
  const databasePaths = getStoragePaths(databaseID)
  await tree.write(
    path.posix.join('storage', databasePaths.dir, 'notes.txt'),
    'not a storage file',
  )
  await tree.write('storage/root.txt', 'ignored at root')
  await tree.write(path.posix.join(
    'storage', databasePaths.dir, 'deep',
    `${getStoragePaths(orphanID).prefix}-deep.jpg`,
  ), 'ignored below max depth')
  return { tree, storageRoot, databaseFile, indexFile }
}

test('purge production differential', async t => {
  for (const dryRun of [true, false]) {
    const node = await setupPurgeTree(`purge-node-${dryRun}`)
    const go = await setupPurgeTree(`purge-go-${dryRun}`)
    t.after(async () => {
      await node.tree.cleanup()
      await go.tree.cleanup()
    })
    await purgeOrphanFiles({ config: {
      storage: { dir: node.storageRoot, dryRun },
      database: { file: node.databaseFile },
      fileIndex: { files: [node.indexFile] },
    } })
    const oracle = { files: await listFiles(node.storageRoot) }
    assertParity(`purge dryRun=${dryRun}`, runGo({
      operation: 'purge', storageDir: go.storageRoot,
      databaseFile: go.databaseFile, fileIndexFiles: [go.indexFile], dryRun,
    }), oracle)
  }
})

test('storage differential comparator has teeth', () => {
  assert.throws(
    () => assertParity('perturbed storage path',
      { dir: 'aa/bb', prefix: 'cc' },
      { dir: 'aa/bc', prefix: 'cc' }),
    /perturbed storage path parity mismatch/,
  )
})
