/**
 * Wire encoding for JavaScript values whose property order matters.
 *
 * JSON objects cannot express undefined, array holes, or lone surrogates, and
 * their property order is not preserved by every decoder, so parity requests
 * carry values in this tagged form instead.
 */
export const number = value => ({ kind: 'number', value })
export const string = value => ({ kind: 'string', value })
export const bool = value => ({ kind: 'bool', value })
export const nil = { kind: 'null' }
export const undef = { kind: 'undefined' }
export const hole = { kind: 'hole' }
export const stringUnits = units => ({ kind: 'stringUnits', units })
export const array = values => ({ kind: 'array', values })
export const object = entries => ({
  kind: 'object',
  entries: entries.map(([name, value]) => ({ name, value })),
})

/** Converts a plain JavaScript value, keeping object property order. */
export const toWire = value => {
  if (value === null) return nil
  if (value === undefined) return undef
  if (Array.isArray(value)) return array(value.map(toWire))
  switch (typeof value) {
    case 'number':
      return number(value)
    case 'string':
      return string(value)
    case 'boolean':
      return bool(value)
    case 'object':
      return object(Object.entries(value).map(([name, nested]) => [name, toWire(nested)]))
    default:
      throw new Error(`cannot encode ${typeof value}`)
  }
}
