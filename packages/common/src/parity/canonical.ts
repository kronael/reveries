export class UndefinedValue {}

export const undefinedValue = new UndefinedValue()

export const float64Hex = (value: number): string => {
  const bytes = new Uint8Array(8)
  const view = new DataView(bytes.buffer)
  if (Number.isNaN(value)) {
    view.setBigUint64(0, 0x7ff8000000000000n)
  } else {
    view.setFloat64(0, value)
  }
  return Array.from(bytes, byte => byte.toString(16).padStart(2, '0')).join('')
}

const isArrayIndex = (key: string): boolean => {
  if (!/^(0|[1-9][0-9]*)$/.test(key)) {
    return false
  }
  const value = Number(key)
  return Number.isSafeInteger(value) && value < 0xffffffff
}

const orderedKeys = (value: object): string[] => {
  const keys = Object.keys(value)
  const indexes = keys.filter(isArrayIndex).sort((a, b) => Number(a) - Number(b))
  const names = keys.filter(key => !isArrayIndex(key)).sort()
  return [...indexes, ...names]
}

export const canonicalValue = (value: unknown): unknown => {
  if (value === undefined || value instanceof UndefinedValue) {
    return { $undefined: true }
  }
  if (typeof value === 'number') {
    return { $f64: float64Hex(value) }
  }
  if (typeof value === 'bigint') {
    return { $bigint: value.toString() }
  }
  if (value instanceof Uint8Array) {
    return {
      $bytes: Array.from(value, byte => byte.toString(16).padStart(2, '0')).join(''),
    }
  }
  if (Array.isArray(value)) {
    return value.map(canonicalValue)
  }
  if (value !== null && typeof value === 'object') {
    const source = value as Record<string, unknown>
    const result: Record<string, unknown> = {}
    for (const key of orderedKeys(source)) {
      result[key] = canonicalValue(source[key])
    }
    return result
  }
  return value
}

export const canonicalJSON = (value: unknown): string =>
  JSON.stringify(canonicalValue(value))
