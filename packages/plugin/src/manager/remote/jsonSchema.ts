export type TJsonSchema = {
  type?: string
  required?: string[]
  properties?: {[key: string]: TJsonSchema}
  items?: TJsonSchema
  minItems?: number
  maxItems?: number
  enum?: unknown[]
}

const SUPPORTED_KEYWORDS = [
  'type', 'required', 'properties', 'items', 'minItems', 'maxItems', 'enum',
  '$schema', 'title', 'description',
]

const SUPPORTED_TYPES = [
  'object', 'array', 'string', 'number', 'integer', 'boolean', 'null',
]

/**
 * Rejects a schema the gallery cannot enforce.
 *
 * Every unimplemented keyword is a check the plugin author believes is running
 * and is not, so an unknown keyword fails registration instead of validating
 * less than the plugin declared.
 */
export function assertSupportedSchema(schema: unknown, path = '$'): void {
  if (typeof schema != 'object' || schema == null || Array.isArray(schema))
    throw new Error(`Schema at ${path} is not an object`)

  const node = schema as {[key: string]: unknown}
  for (const keyword of Object.keys(node)) {
    if (!SUPPORTED_KEYWORDS.includes(keyword))
      throw new Error(`Schema at ${path} uses unsupported keyword ${keyword}`)
  }
  if (typeof node.type == 'string' && !SUPPORTED_TYPES.includes(node.type))
    throw new Error(`Schema at ${path} uses unsupported type ${node.type}`)

  const properties = node.properties
  if (properties != null) {
    if (typeof properties != 'object' || Array.isArray(properties))
      throw new Error(`Schema at ${path}.properties is not an object`)
    for (const [key, child] of Object.entries(properties))
      assertSupportedSchema(child, `${path}.${key}`)
  }
  if (node.items != null)
    assertSupportedSchema(node.items, `${path}[]`)
}

export function validateBySchema(
  value: unknown,
  schema: TJsonSchema,
  path = '$',
): string | null {
  const typeError = checkType(value, schema.type, path)
  if (typeError)
    return typeError

  if (schema.enum && !schema.enum.some(allowed => allowed === value))
    return `${path} is not one of the allowed values`

  if (Array.isArray(value))
    return validateArray(value, schema, path)

  if (isPlainObject(value))
    return validateObject(value, schema, path)

  return null
}

function validateArray(
  value: unknown[],
  schema: TJsonSchema,
  path: string,
): string | null {
  if (typeof schema.minItems == 'number' && value.length < schema.minItems)
    return `${path} has ${value.length} items, at least ${schema.minItems} required`
  if (typeof schema.maxItems == 'number' && value.length > schema.maxItems)
    return `${path} has ${value.length} items, at most ${schema.maxItems} allowed`
  if (!schema.items)
    return null

  for (const [index, item] of value.entries()) {
    const error = validateBySchema(item, schema.items, `${path}[${index}]`)
    if (error)
      return error
  }
  return null
}

function validateObject(
  value: {[key: string]: unknown},
  schema: TJsonSchema,
  path: string,
): string | null {
  for (const key of schema.required || []) {
    if (typeof value[key] == 'undefined')
      return `${path}.${key} is required`
  }
  for (const [key, child] of Object.entries(schema.properties || {})) {
    if (typeof value[key] == 'undefined')
      continue
    const error = validateBySchema(value[key], child, `${path}.${key}`)
    if (error)
      return error
  }
  return null
}

function checkType(value: unknown, type: string | undefined, path: string): string | null {
  if (!type)
    return null
  if (type == 'object' && !isPlainObject(value))
    return `${path} is not an object`
  if (type == 'array' && !Array.isArray(value))
    return `${path} is not an array`
  if (type == 'string' && typeof value != 'string')
    return `${path} is not a string`
  if (type == 'number' && (typeof value != 'number' || !Number.isFinite(value)))
    return `${path} is not a number`
  if (type == 'integer' && !Number.isInteger(value))
    return `${path} is not an integer`
  if (type == 'boolean' && typeof value != 'boolean')
    return `${path} is not a boolean`
  if (type == 'null' && value !== null)
    return `${path} is not null`
  return null
}

function isPlainObject(value: unknown): value is {[key: string]: unknown} {
  return typeof value == 'object' && value != null && !Array.isArray(value)
}
