import { TRemoteField } from './descriptor.js'

/**
 * Folds an extraction artifact onto a database entry by declared paths.
 *
 * A plugin ships no mapper: it names where a value sits in its own response
 * and where it belongs on the entry. A path the artifact does not carry is
 * left unwritten rather than written as undefined.
 */
export function foldFields(
  artifact: unknown,
  fields: TRemoteField[],
  media: {[key: string]: any},
) {
  for (const field of fields) {
    const value = readPath(artifact, field.from)
    if (typeof value == 'undefined')
      continue
    writePath(media, field.to, value)
  }
}

export function readPath(source: unknown, path: string): unknown {
  let current = source
  for (const key of path.split('.')) {
    if (typeof current != 'object' || current == null)
      return undefined
    current = (current as {[key: string]: unknown})[key]
  }
  return current
}

export function writePath(target: {[key: string]: any}, path: string, value: unknown) {
  const keys = path.split('.')
  const last = keys.pop()
  if (!last)
    return

  let current = target
  for (const key of keys) {
    if (typeof current[key] != 'object' || current[key] == null)
      current[key] = {}
    current = current[key]
  }
  current[last] = value
}
