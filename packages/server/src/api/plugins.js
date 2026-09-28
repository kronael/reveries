import Logger from '@home-gallery/logger'

const log = Logger('server.api.plugins')

const toExtensions = (extensions, plugin) => extensions
  .filter(extension => extension.plugin == plugin)
  .map(({type, extension}) => ({type, name: extension.name}))

const toCapabilities = descriptor => (descriptor?.capabilities || [])
  .map(({name, hooks, entrySuffix, mediaTypes, fields}) => ({
    name,
    hooks,
    entrySuffix,
    mediaTypes,
    entryFields: (fields || []).map(field => field.to)
  }))

const toServiceState = service => {
  if (service.registered) {
    return 'registered'
  }
  return service.error ? 'failed' : 'disabled'
}

const toPackagePlugin = (plugin, extensions) => ({
  name: plugin.name,
  version: plugin.version,
  kind: 'package',
  state: 'registered',
  requires: plugin.requires || [],
  extensions: toExtensions(extensions, plugin)
})

const toServicePlugin = async (service, plugins, extensions) => {
  const descriptor = service.descriptor
  const plugin = plugins.find(p => p.name == descriptor?.name)
  const health = await service.client.getHealth()

  return {
    name: descriptor?.name || service.url,
    version: descriptor?.version || null,
    kind: 'service',
    state: toServiceState(service),
    url: service.url,
    apiVersion: descriptor?.apiVersion || null,
    error: service.error,
    ready: health.ready,
    healthError: health.error,
    capabilities: toCapabilities(descriptor),
    extensions: plugin ? toExtensions(extensions, plugin) : []
  }
}

/**
 * @param {import('../types.js').TServerContext} context
 */
export async function pluginsApi(context) {
  const { router, pluginManager } = context

  router.get('/api/plugins.json', (_, res) => {
    const plugins = pluginManager.getPlugins()
    const extensions = pluginManager.getExtensions()
    const services = pluginManager.getPluginServices()
    const serviceNames = services.map(service => service.descriptor?.name)

    Promise.all(services.map(service => toServicePlugin(service, plugins, extensions)))
      .then(servicePlugins => {
        const packagePlugins = plugins
          .filter(plugin => !serviceNames.includes(plugin.name))
          .map(plugin => toPackagePlugin(plugin, extensions))

        res.json({data: [...packagePlugins, ...servicePlugins]})
      })
      .catch(err => {
        log.error(err, `Failed to describe plugins: ${err}`)
        res.status(500).json({error: {code: 'plugins_failed', message: 'Could not describe plugins'}})
      })
  })
}
