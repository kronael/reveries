import fs from 'fs/promises'
import path from 'path';
import url from 'url'

import { TGalleryConfig, TLogger, TPlugin } from "@home-gallery/types";
import Logger from "@home-gallery/logger";

import { TPluginContext, TPluginService } from "../types.js";
import { PluginSchema } from '../pluginSchemas.js';
import { RemotePluginClient } from '../remote/client.js';
import { TRemoteDescriptor, parseDescriptor } from '../remote/descriptor.js';
import { assertSupportedSchema } from '../remote/jsonSchema.js';
import { IMAGE_PREVIEW_PLUGIN, TCapabilitySchemas, createRemotePlugin } from '../remote/remotePlugin.js';
import { resolveBrowserEntry, resolvePackageEntry } from './pkg.js';
import { resolveValid } from './resolve.js';

const REMOTE_TIMEOUT = 30

type TPluginOption = {
  file?: string
  publicDir?: string
  browserOnly?: boolean
  service?: TPluginService
}

export class PluginLoader {
  plugins: TPluginContext[] = []
  services: TPluginService[] = []
  log: TLogger = Logger('pluginLoader')
  config: TGalleryConfig

  constructor(config: TGalleryConfig) {
    this.config = config
  }

  async importPlugin(file: string, options: TPluginOption = {}) {
    // On Windows, absolute paths must be valid file:// URLs
    const fileUrl = url.pathToFileURL(file).href
    const module = await import(fileUrl)
    const plugin = module.default ?? module
    await PluginSchema.validate(plugin)
      .catch((err: any) => {
        throw new Error(`Invalid plugin file ${file}: ${err}. Skip it`, {cause: err})
      })

    return this.addPlugin(plugin, {...options, file})
  }

  async addPlugin(plugin: any, options: TPluginOption = {}) {
    const { name } = plugin

    const nameExists = this.plugins.find(ctx => ctx.plugin.name == name)
    if (nameExists) {
      throw new Error(`Duplicate plugin name ${plugin.name}`)
    }
    if (this.config.pluginManager?.disabled?.includes(name)) {
      this.log.debug(`Skip loading disabled plugin ${plugin.name}`)
      return
    }
    if (options.browserOnly && !plugin.environments) {
      plugin.environments = ['browser']
    }

    this.plugins.push({
      plugin,
      file: options.file || null,
      publicDir: options.publicDir || null,
      service: options.service || null,
      initialized: false
    })
    return plugin
  }

  /**
   * Registers one plugin service from its base URL.
   *
   * The URL is the whole gallery-side configuration: name, version, wire
   * version and every hook detail come from the descriptor the service
   * serves. The result is an ordinary plugin, so the duplicate-name check and
   * the dependency resolution below apply to it unchanged.
   */
  async loadRemotePlugin(url: string) {
    const client = new RemotePluginClient(url, REMOTE_TIMEOUT)
    const service: TPluginService = {url, client, descriptor: null, registered: false, error: null}
    this.services.push(service)

    try {
      const descriptor = await parseDescriptor(await client.getDescriptor(), url)
      service.descriptor = descriptor

      const schemas = await this.#loadExtractSchemas(client, descriptor)
      const servesExtraction = this.plugins.some(ctx => ctx.plugin.name == IMAGE_PREVIEW_PLUGIN)
      const plugin = await this.addPlugin(createRemotePlugin(descriptor, client, schemas, servesExtraction), {service})
      service.registered = !!plugin
      return plugin
    } catch (err: any) {
      service.error = `${err.message || err}`
      throw err
    }
  }

  async #loadExtractSchemas(client: RemotePluginClient, descriptor: TRemoteDescriptor) {
    const schemas: TCapabilitySchemas = {}
    for (let capability of descriptor.capabilities) {
      if (!capability.hooks.includes('extractor')) {
        continue
      }
      const schema = await client.getExtractSchema(capability.name)
      assertSupportedSchema(schema, `${descriptor.name}.${capability.name}`)
      schemas[capability.name] = schema
    }
    return schemas
  }

  async readPackageJson(file: string) {
    const data = await fs.readFile(file, 'utf-8')
    try {
      return JSON.parse(data)
    } catch (err) {
      throw new Error(`Invalid format for ${file}: ${err}`)
    }
  }

  async getPackageEntry(pkg: any, dir: string) {
    const main = resolvePackageEntry(pkg)
    if (main) {
      return path.resolve(dir, main)
    }

    const files = await fs.readdir(dir)
    const index = ['index.js', 'index.mjs', 'index.cjs'].find(index => files.includes(index))
    if (index) {
      return path.resolve(dir, index)
    }

    throw new Error(`Could not resolve package entry for ${path.join(dir, 'package.json')}`)
  }

  async #loadBrowserEntry(pkg: any, dir: string) {
    const browserEntry = resolveBrowserEntry(pkg)
    if (!browserEntry) {
      return
    }
    const browserEntryFile = path.resolve(dir, browserEntry)
    return this.importPlugin(browserEntryFile, {publicDir: path.dirname(browserEntryFile), browserOnly: true})
  }

  async loadPlugin(dirOrFile: string, baseDir: string | null = null) {
    const stat = await fs.stat(dirOrFile)

    if (stat.isFile() && dirOrFile.match(/\.[mc]?js$/)) {
      return this.importPlugin(path.resolve(dirOrFile), baseDir ? {publicDir: path.dirname(dirOrFile)} : {})
    } else if (stat.isDirectory()) {
      const files = await fs.readdir(dirOrFile)
      if (files.includes('package.json')) {
        const pkg = await this.readPackageJson(path.resolve(dirOrFile, 'package.json'))
        await this.#loadBrowserEntry(pkg, dirOrFile)
        const packageEntry = await this.getPackageEntry(pkg, dirOrFile)
        return this.importPlugin(packageEntry, {publicDir: path.dirname(packageEntry)})
      }
      const indexFile = ['index.js', 'index.mjs', 'index.cjs'].find(index => files.includes(index))
      if (!indexFile) {
        throw new Error(`Could not find index file in plugin directory ${dirOrFile}`)
      }
      return this.importPlugin(path.resolve(dirOrFile, indexFile), !indexFile.endsWith('.cjs') ? {publicDir: dirOrFile} : {})
    } else {
      throw new Error(`Invalid plugin location ${dirOrFile}`)
    }
  }

  async loadPluginDir(fileOrDir: string) {
    const t0 = new Date()
    const dirPlugins: TPlugin[] = []

    const pluginDir = path.resolve(fileOrDir)
    const exists = await fs.access(fileOrDir).then(() => true, () => false)
    if (!exists) {
      this.log.warn(`Plugin dir ${pluginDir} does not exists. Skip it`)
      return
    }

    const stat = await fs.stat(fileOrDir)
    if (stat.isFile()) {
      return this.loadPlugin(fileOrDir)
    } else if (!stat.isDirectory()) {
      throw new Error(`Plugin file ${fileOrDir} is not a file or a directory`)
    }

    const files = await fs.readdir(fileOrDir)
    for (let file of files) {
      const pluginFile = path.resolve(fileOrDir, file)
      const stat = await fs.stat(pluginFile)
      if (!stat.isDirectory() && !stat.isFile()) {
        continue
      }

      await this.loadPlugin(pluginFile, fileOrDir)
        .then(plugin => plugin && dirPlugins.push(plugin))
        .catch(err => this.log.warn(err, `Failed to load plugin from ${pluginFile}: ${err}`))
    }

    if (!dirPlugins.length) {
      this.log.info(t0, `No plugins found in directory ${fileOrDir}`)
    } else {
      this.log.debug(t0, `Loaded ${dirPlugins.length} plugins from directory ${fileOrDir}: ${dirPlugins.map(p => p.name).join(', ')}`)
    }
  }

  getResolvedPlugins() {
    return resolveValid(this.plugins)
  }

}