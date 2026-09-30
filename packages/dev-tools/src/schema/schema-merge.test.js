import { test } from 'node:test';
import assert from 'node:assert/strict';

import { insertSchema } from './schema-merge.js'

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
      $id: 'https://schema.home-gallery.org/gallery.config.schema.json#foo.bar',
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
