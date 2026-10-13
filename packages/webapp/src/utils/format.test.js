import assert from 'node:assert/strict'
import { test } from 'vitest'

import { humanizeDuration } from './format.ts'

/** Numeric and clock durations display rounded, valid times. */
test('numeric and ExifTool clock durations display valid times', () => {
  for (const [duration, expected] of [
    [0, '00:00'],
    [61.3, '01:01'],
    [59.9, '01:00'],
    [3600, '1:00:00'],
    ['00:00:01.000000000', '00:01'],
    ['01:02:03.500', '1:02:04'],
  ]) {
    assert.equal(humanizeDuration(duration), expected)
  }
})

/** Invalid media durations throw an error. */
test('invalid media durations surface an error', () => {
  for (const duration of [-1, Infinity, NaN, '', 'bad', '01::02']) {
    assert.throws(() => humanizeDuration(duration), /Invalid media duration/)
  }
})
