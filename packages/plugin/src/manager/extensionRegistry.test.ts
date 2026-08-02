import t from 'tap'

import { ExtensionRegistry } from './extensionRegistry.js'
import { QuerySchema } from './pluginSchemas.js'

t.test('ExtensionRegistry', async t => {
  t.test('success', async t => {
    const registry = new ExtensionRegistry({
      'query': QuerySchema
    })

    const plugin = {
      name: 'Acme',
      version: '1.0',
      async initialize() {
      }
    }

    t.resolves(registry.register(plugin, 'query', {
      name: 'acme',
      textFn: () => ''
    }))
  })

  t.test('reject on invalid extension', async t => {
    const registry = new ExtensionRegistry({
      'query': QuerySchema
    })

    const plugin = {
      name: 'Acme',
      version: '1.0',
      async initialize() {
      }
    }

    t.rejects(registry.register(plugin, 'query', {
      name: 'acme'
    }))
  })

  t.test('accept asynchronous query preparation', async t => {
    const registry = new ExtensionRegistry({
      'query': QuerySchema
    })
    const plugin = {
      name: 'Acme',
      version: '1.0',
      async initialize() {
      }
    }

    t.resolves(registry.register(plugin, 'query', {
      name: 'prepared',
      async prepareQuery() {
      }
    }))
  })

  t.test('reject on unknown extension type', async t => {
    const registry = new ExtensionRegistry({
      'query': QuerySchema
    })

    const plugin = {
      name: 'Acme',
      version: '1.0',
      async initialize() {
      }
    }

    t.rejects(registry.register(plugin, 'extractor', {
      name: 'acme',
      async create() {
      }
    }))
  })
})
