import * as Yup from 'yup'

import { SemVer } from '../load/semver.js'

export const REMOTE_API_VERSION = '1.0'

/**
 * The hook families the gallery owns. A plugin attaches to these and cannot
 * invent a fifth.
 *
 * `query` and `ui` are named so a plugin author sees the whole surface; the
 * gallery binds a remote descriptor to the two below and fails registration
 * for the others rather than registering a hook that does nothing.
 */
export const HOOK_FAMILIES = ['extractor', 'database', 'query', 'ui']

export const BOUND_HOOKS = ['extractor', 'database']

/**
 * The entry namespace a remote plugin may write. `media.id`, `media.hash` and
 * every built-in field stay out of reach of a descriptor fetched over the
 * network.
 */
export const FIELD_TARGET_ROOT = 'plugin'

export type TRemoteField = {
  from: string
  to: string
}

export type TRemoteCapability = {
  name: string
  hooks: string[]
  entrySuffix: string
  mediaTypes: string[]
  fields: TRemoteField[]
}

export type TRemoteDescriptor = {
  name: string
  version: string
  apiVersion: string
  requires?: string[]
  capabilities: TRemoteCapability[]
}

const FieldSchema = Yup.object({
  'from': Yup.string().required(),
  'to': Yup.string().required(),
})

const CapabilitySchema = Yup.object({
  'name': Yup.string().required(),
  'hooks': Yup.array().of(Yup.string().required()).min(1).required(),
  'entrySuffix': Yup.string().required(),
  'mediaTypes': Yup.array().of(Yup.string().required()).min(1).required(),
  'fields': Yup.array().of(FieldSchema).optional().default([]),
})

export const DescriptorSchema = Yup.object({
  'name': Yup.string().required(),
  'version': Yup.string().required(),
  'apiVersion': Yup.string().required(),
  'requires': Yup.array().of(Yup.string().required()).optional(),
  'capabilities': Yup.array().of(CapabilitySchema).min(1).required(),
})

export async function parseDescriptor(body: unknown, url: string): Promise<TRemoteDescriptor> {
  const descriptor = await DescriptorSchema.validate(body)
    .catch((err: any) => {
      throw new Error(`Invalid plugin descriptor from ${url}: ${err}`, {cause: err})
    })

  assertRegistrable(descriptor as TRemoteDescriptor, url)
  return descriptor as TRemoteDescriptor
}

function assertRegistrable(descriptor: TRemoteDescriptor, url: string) {
  const supported = new SemVer(REMOTE_API_VERSION)
  if (!supported.matches(new SemVer(descriptor.apiVersion))) {
    throw new Error(
      `Plugin ${descriptor.name} from ${url} speaks apiVersion ` +
      `${descriptor.apiVersion}, gallery speaks ${REMOTE_API_VERSION}`
    )
  }

  const names: string[] = []
  for (const capability of descriptor.capabilities) {
    if (names.includes(capability.name))
      throw new Error(`Plugin ${descriptor.name} from ${url} declares capability ${capability.name} twice`)
    names.push(capability.name)

    assertHooks(descriptor, capability, url)
    assertEntrySuffix(descriptor, capability, url)
    assertFieldTargets(descriptor, capability, url)
  }
}

function assertHooks(descriptor: TRemoteDescriptor, capability: TRemoteCapability, url: string) {
  for (const hook of capability.hooks) {
    if (!HOOK_FAMILIES.includes(hook)) {
      throw new Error(
        `Plugin ${descriptor.name} from ${url} declares unknown hook ${hook} ` +
        `for capability ${capability.name}. Known hooks are ${HOOK_FAMILIES.join(', ')}`
      )
    }
    if (!BOUND_HOOKS.includes(hook)) {
      throw new Error(
        `Plugin ${descriptor.name} from ${url} declares hook ${hook} for ` +
        `capability ${capability.name}, which the gallery does not serve for remote plugins`
      )
    }
  }
}

function assertEntrySuffix(descriptor: TRemoteDescriptor, capability: TRemoteCapability, url: string) {
  if (!capability.entrySuffix.endsWith('.json')) {
    throw new Error(
      `Plugin ${descriptor.name} from ${url} declares entrySuffix ` +
      `${capability.entrySuffix} for capability ${capability.name}, which is not a .json suffix`
    )
  }
}

function assertFieldTargets(descriptor: TRemoteDescriptor, capability: TRemoteCapability, url: string) {
  for (const field of capability.fields) {
    if (field.to != FIELD_TARGET_ROOT && !field.to.startsWith(`${FIELD_TARGET_ROOT}.`)) {
      throw new Error(
        `Plugin ${descriptor.name} from ${url} maps capability ${capability.name} ` +
        `to ${field.to}, outside the ${FIELD_TARGET_ROOT} namespace`
      )
    }
  }
}
