import { test } from 'node:test';
import assert from 'node:assert/strict';

import { mkdtemp, readFile, writeFile } from 'node:fs/promises'
import { tmpdir } from 'node:os'
import { join } from 'node:path'

import { insertSchema, schemaMerge } from './schema-merge.js'

/** Merging sub-schemas writes JSON that ends with a newline, in includes order. */
test('schemaMerge()', async () => {
  process.chdir(await mkdtemp(join(tmpdir(), 'schema-merge-')))
  const includes = ['z.schema.json', 'y.schema.json', 'x.schema.json']
  const config = { schema: 'out.schema.json', source: 'base.schema.json', includes }
  await writeFile('package.json', JSON.stringify({ reveries: { config } }))
  await writeFile('base.schema.json', '{"type":"object","properties":{}}')
  for (const name of ['x', 'y', 'z'])
    await writeFile(`${name}.schema.json`, `{"$id":"https://x/","type":"object","properties":{"${name}":{"type":"string"}}}`)

  await schemaMerge()

  const text = await readFile('out.schema.json', 'utf-8')
  assert.ok(text.endsWith('}\n'))
  assert.deepEqual(Object.keys(JSON.parse(text).properties), ['z', 'y', 'x'])
})

test('insertSchema()', async t => {
  await t.test('basic', async () => {
    const target = {
      type: 'object',
      properties: {}
    }

    insertSchema(target, {
      type: 'string',
    }, ['foo'])


    assert.deepEqual(target, {
      type: 'object',
      properties: {
        foo: {
          type: 'string'
        }
      }
    })
  })

  await t.test('nested', async () => {
    const target = {
      type: 'object',
      properties: {}
    }

    insertSchema(target, {
      type: 'string',
    }, ['foo', 'bar'])


    assert.deepEqual(target, {
      type: 'object',
      properties: {
        foo: {
          type: 'object',
          properties: {
            bar: {
              type: 'string'
            }
          }
        }
      }
    })
  })


  await t.test('drops the identity the path already encodes', async () => {
    const target = {
      type: 'object',
      properties: {}
    }

    insertSchema(target, {
      $schema: 'https://json-schema.org/draft/2020-12/schema',
      $id: 'https://example.test/config.schema.json#foo.bar',
      type: 'string',
    }, ['foo', 'bar'])


    assert.deepEqual(target, {
      type: 'object',
      properties: {
        foo: {
          type: 'object',
          properties: {
            bar: {
              type: 'string'
            }
          }
        }
      }
    })
  })

  await t.test('Root merge', async () => {
    const target = {
      type: 'object',
      properties: {}
    }

    insertSchema(target, {
      type: 'object',
      properties: {
        foo: {
          type: 'string'
        }
      }
    }, [])


    assert.deepEqual(target, {
      type: 'object',
      properties: {
        foo: {
          type: 'string'
        }
      }
    })
  })

  await t.test('Invalid merge on root', async () => {
    const target = {
      type: 'object',
      properties: {}
    }

    insertSchema(target, {
      type: 'string',
    }, [])


    assert.deepEqual(target, {
      type: 'object',
      properties: {
      }
    })
  })
})
