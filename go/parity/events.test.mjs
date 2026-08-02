import assert from 'node:assert/strict'
import { createHash } from 'node:crypto'
import { mkdtemp, readFile, rmdir, unlink, writeFile } from 'node:fs/promises'
import { tmpdir } from 'node:os'
import { join } from 'node:path'
import { spawnSync } from 'node:child_process'
import test from 'node:test'

import {
  appendEvents,
  applyEvents,
  createHeader,
  isEventTypeCompatible,
  mergeEvents,
  readEvents,
  writeEvents,
} from '../../packages/events/dist/node.js'

import { assertParity } from './compare.mjs'

const parityBinary = process.env.PARITY_BIN

function runGo(request) {
  const result = spawnSync(parityBinary, ['events'], {
    encoding: 'utf8',
    input: JSON.stringify(request),
  })
  assert.equal(result.status, 0, result.stderr)
  return JSON.parse(result.stdout)
}

function withFixedDate(epochMS, operation) {
  const NativeDate = globalThis.Date
  globalThis.Date = class extends NativeDate {
    constructor(...values) {
      super(...(values.length ? values : [epochMS]))
    }

    static now() {
      return epochMS
    }
  }
  return Promise.resolve()
    .then(operation)
    .finally(() => { globalThis.Date = NativeDate })
}

async function withFile(operation) {
  const directory = await mkdtemp(join(tmpdir(), 'reveries-events-node-'))
  const filename = join(directory, 'events.ndjson')
  try {
    return await operation(filename)
  } finally {
    await unlink(filename).catch(() => {})
    await rmdir(directory)
  }
}

test('events production oracle is pinned', async () => {
  assert.equal(process.versions.node, '22.23.2')
  const hashes = {
    'append-event.js': 'dd973f4abe4d8a9857b999e51edeb9703f10de3d70c46ef2c96731b2129918ad',
    'apply-events.js': 'c20edb47cfbd81f7c926ffc447bef67f53cab6d61c323effbdde67af71f53981',
    'header.js': '38f0758b565d826cf167d28c7d764ea9d4ad0651e85f957e3e2928be5d8026d9',
    'merge-events.js': '41f4ab0fa99c4546ea85f41955fbf781538e95d39223dddb217d9ee43b28bcf6',
    'node.js': '900d55c8ffeea7271210c65cc9f82646ed682b12d3ecbabbab39d6579eaf19b8',
    'read-events.js': '0eb7d08d88a10f52290adde3e602e2e8b54861781924b2f66c13eec8a54b9261',
  }
  for (const [name, expected] of Object.entries(hashes)) {
    const source = await readFile(new URL(`../../packages/events/dist/${name}`, import.meta.url))
    assert.equal(createHash('sha256').update(source).digest('hex'), expected)
  }
})

test('event headers and compatibility match production', async () => {
  const epochMS = 1706933106789
  const oracle = await withFixedDate(epochMS, () => createHeader())
  assertParity('header Go', runGo({ operation: 'header', epochMS }), oracle)
  for (const type of [
    'home-gallery/events@1.0',
    'home-gallery/events@1.999',
    'home-gallery/events@2.0',
    '',
  ]) {
    const expected = { compatible: isEventTypeCompatible(type) }
    assertParity(`compatible Go ${type}`, runGo({ operation: 'compatible', type }), expected)
  }
})

test('event application matches mutation and value behavior', () => {
  const cases = [
    {
      entries: [{ id: '1', updated: '2022-01-01', tags: ['old', 'keep'] }, { id: '1' }],
      events: [{
        type: 'userAction', id: '5', date: '2022-02-22', targetIds: ['1', '1'],
        actions: [{ action: 'removeTag', value: 'old' }, { action: 'addTag', value: 'new' }],
      }, {
        type: 'userAction', id: '6', targetIds: ['1'],
        actions: [{ action: 'addTag', value: 'later' }],
      }],
    },
    {
      entries: [{ id: '1', tags: ['same'] }],
      events: [{
        type: 'userAction', id: 'same', targetIds: ['1'],
        actions: [{ action: 'addTag', value: 'same' }],
      }, {
        type: 'userAction', id: 'unknown', targetIds: ['1'],
        actions: [{ action: 'futureAction', value: 'x' }],
      }, {
        type: 'invalid', id: 'skip', targetIds: ['1'],
        actions: [{ action: 'addTag', value: 'wrong' }],
      }],
    },
    {
      entries: [{ id: '1', tags: ['foo'], appliedEventIds: ['done'] }],
      events: [{
        type: 'userAction', id: 'done', targetIds: ['1'],
        actions: [{ action: 'removeTag', value: 'foo' }],
      }, {
        type: 'userAction', id: 'remove', date: '', targetIds: ['1'],
        actions: [{ action: 'removeTag', value: 'foo' }],
      }],
    },
    {
      entries: [{ id: '1', updated: null, tags: null, appliedEventIds: null }],
      events: [{
        type: 'userAction', id: 'nullable', targetIds: ['1'],
        actions: [{ action: 'futureAction', value: 'x' }],
      }],
    },
  ]
  for (const fixture of cases) {
    const entries = structuredClone(fixture.entries)
    const changed = applyEvents(entries, structuredClone(fixture.events))
    const oracle = { changed, entries }
    assertParity('apply Go', runGo({ operation: 'apply', ...fixture }), oracle)
  }
})

test('prototype-like IDs are an intentional safety divergence', () => {
  const entries = [{ id: '__proto__' }]
  const events = [{
    type: 'userAction', id: 'event', targetIds: ['__proto__'],
    actions: [{ action: 'addTag', value: 'safe' }],
  }]
  assert.throws(
    () => applyEvents(structuredClone(entries), structuredClone(events)),
    TypeError,
  )
  assert.deepEqual(runGo({ operation: 'apply', entries, events }), {
    changed: [{ id: '__proto__', tags: ['safe'], appliedEventIds: ['event'] }],
    entries: [{ id: '__proto__', tags: ['safe'], appliedEventIds: ['event'] }],
  })
})

test('event NDJSON write, append, and read match production bytes', async () => {
  const epochMS = 1706933106789
  const events = [{
    type: 'userAction', id: 'a', date: '2024-01-01', targetIds: ['1'],
    actions: [{ action: 'addTag', value: '<x>' }],
  }]
  const append = [{
    type: 'userAction', id: 'b', targetIds: ['2'],
    actions: [{ action: 'removeTag', value: 'x' }],
  }, {
    type: 'userAction', id: 'null-date', date: null, targetIds: [], actions: [],
  }]
  const oracle = await withFile(filename => withFixedDate(epochMS, async () => {
    await writeEvents(filename, structuredClone(events))
    await appendEvents(filename, structuredClone(append))
    return {
      data: await readFile(filename, 'utf8'),
      database: await readEvents(filename),
    }
  }))
  assertParity('file Go', runGo({ operation: 'file', epochMS, events, append }), oracle)
})

test('event reader recovery and errors match production', async () => {
  const inputs = [
    'not-json\n{"type":"home-gallery/events@1.9","created":"x"}\n' +
      'broken\n{"type":"userAction","id":"ok","targetIds":[],"actions":[]}\n',
    '',
    '{"type":"other@1.0"}\n',
    '{"z":1,"type":"bad","a":2}\n',
    '{"z":1e2,"s":"\\u0061","dup":1,"dup":2,"type":"bad"}\n',
    '{"s":"\\ud800","type":"bad"}\n',
    '{"type":"bad","padding":"xxxxxxxxxxxxxxxxxxx😀"}\n',
    '[]\n{"type":"home-gallery/events@1.0","created":"too-late"}\n',
    '{"type":"home-gallery/events@1.0","created":"x","extension":true}\n' +
      'null\n42\n[]\n"hi"\n' +
      '{"type":"userAction","id":"e","targetIds":[],"actions":[],"extension":{"x":1}}\n',
  ]
  for (const raw of inputs) {
    const oracle = await withFile(async filename => {
      await writeFile(filename, raw)
      try {
        return { database: await readEvents(filename) }
      } catch (error) {
        return { error: error.message }
      }
    })
    assertParity('read Go', runGo({ operation: 'read', raw }), oracle)
  }
})

test('event merge dedupe and V8 date ordering match production', async () => {
  const epochMS = 1706933106789
  const dated = date => ({
    type: 'userAction', id: `date-${date}`, date, targetIds: ['1'], actions: [],
  })
  const undated = id => ({ type: 'userAction', id, targetIds: ['1'], actions: [] })
  const fixtures = [{
    events: [dated('2024-03-01'), undated('old-no-date'), {
      type: 'userAction', id: 'extended', targetIds: [], actions: [], extension: { x: 1 },
    }],
    append: [dated('2024-03-01'), dated('2024-01-01'), undated('new-a'), undated('new-b')],
  }, {
    events: [dated('2024-03-01')],
    append: [dated('2024-03-01')],
  }, {
    events: [undated('old')],
    append: [],
  }]
  for (const fixture of fixtures) {
    const oracle = await withFile(filename => withFixedDate(epochMS, async () => {
      await writeEvents(filename, structuredClone(fixture.events))
      const unique = await mergeEvents(filename, structuredClone(fixture.append))
      return {
        unique: unique === undefined
          ? { kind: 'undefined' }
          : { kind: 'value', value: unique },
        events: (await readEvents(filename)).data,
      }
    }))
    assertParity('merge Go', runGo({ operation: 'merge', epochMS, ...fixture }), oracle)
  }
})

test('event merge normalizes parsed JSON exactly like production', async () => {
  const epochMS = 1706933106789
  const raw = '{"type":"home-gallery/events@1.0","created":"old"}\n' +
    '{"type":"userAction","id":"old","targetIds":[],"actions":[],' +
    '"extension":1e2,"text":"\\u0061","dup":1,"dup":2,"huge":1e400,' +
    '"lone":"\\ud800","extra":{"10":"ten","2":"two","a":1}}\n' +
    '{"type":"userAction","id":5,"date":5,"targetIds":[],"actions":[]}\n' +
    '{"type":"userAction","id":10,"date":10,"targetIds":[],"actions":[]}\n'
  const append = [{
    type: 'userAction', id: 'new', targetIds: [], actions: [], extension: '<x>',
  }, {
    type: 'userAction', id: '5', date: 'duplicate', targetIds: [], actions: [],
  }, {
    type: 'userAction', id: '20', date: '20', targetIds: [], actions: [],
  }]
  const oracle = await withFile(async filename => {
    await writeFile(filename, raw)
    return withFixedDate(epochMS, async () => {
      await mergeEvents(filename, structuredClone(append))
      return { data: await readFile(filename, 'utf8') }
    })
  })
  assertParity(
    'raw merge Go',
    runGo({ operation: 'mergeRaw', epochMS, raw, append }),
    oracle,
  )
})

test('event merge rejects null records exactly like production', async () => {
  const epochMS = 1706933106789
  const fixtures = [{
    raw: '{"type":"home-gallery/events@1.0","created":"old"}\nnull\n',
    append: [{ type: 'userAction', id: 'new', targetIds: [], actions: [] }],
  }, {
    raw: '{"type":"home-gallery/events@1.0","created":"old"}\n',
    append: [null],
  }]
  for (const fixture of fixtures) {
    const oracle = await withFile(async filename => {
      await writeFile(filename, fixture.raw)
      return withFixedDate(epochMS, async () => {
        try {
          await mergeEvents(filename, structuredClone(fixture.append))
          return { error: null }
        } catch (error) {
          return { error: error.message }
        }
      })
    })
    assertParity(
      'null merge Go',
      runGo({ operation: 'mergeRaw', epochMS, ...fixture }),
      oracle,
    )
  }
})

test('events comparator rejects a changed mutation', () => {
  assert.throws(
    () => assertParity('perturbed events', { entries: [{ id: '1' }] }, { entries: [] }),
    /perturbed events parity mismatch/,
  )
})
