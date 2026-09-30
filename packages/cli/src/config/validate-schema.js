import { readFileSync } from 'fs'

import Ajv from 'ajv/dist/2020.js'

const schemaFile = new URL('../../../../gallery.config.schema.json', import.meta.url)
const schema = JSON.parse(readFileSync(schemaFile, 'utf-8'))

const validate = new Ajv({allErrors: true}).compile(schema)

const toMessage = error => {
  const path = error.instancePath || '/'
  const unknown = error.params?.additionalProperty
  return unknown ? `  ${path}: unknown key '${unknown}'` : `  ${path}: ${error.message}`
}

/**
 * Fails a configuration that does not match gallery.config.schema.json.
 *
 * An unknown or mistyped key is a startup error: a typo must never be retained
 * beside the default it was meant to replace.
 */
export const validateSchema = config => {
  if (validate(config)) {
    return
  }

  const messages = validate.errors.map(toMessage)
  throw new Error(`Configuration does not match the gallery config schema:\n${messages.join('\n')}`)
}
