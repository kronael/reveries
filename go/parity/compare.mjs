import assert from 'node:assert/strict'

export function assertParity(label, actual, expected) {
  try {
    assert.deepStrictEqual(actual, expected)
  } catch (error) {
    throw new Error(`${label} parity mismatch`, { cause: error })
  }
}
