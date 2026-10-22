import assert from 'node:assert/strict'
import { test } from 'vitest'

import {
  formatDate, formatDay, formatDayTime, humanizeBytes, humanizeDuration, plural, queryLabel,
} from './format.ts'

/** A date that does not parse shows as written, with or without a format. */
test('a malformed date is returned as written', () => {
  assert.equal(formatDay('not-a-date'), 'not-a-date')
  assert.equal(formatDayTime('not-a-date'), 'not-a-date')
  assert.equal(formatDay('not-a-date', '%d.%m.%Y'), 'not-a-date')
  assert.equal(formatDayTime('not-a-date', {date: '%d.%m.%Y'}), 'not-a-date not-a-date')
  assert.equal(formatDate('%d.%m.%Y', 'not-a-date'), 'not-a-date')
  assert.equal(formatDay(''), '')
})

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

/** Counts take the singular for one and the plural otherwise. */
test('counts use the plural rule', () => {
  assert.equal(plural(0, 'photo'), '0 photos')
  assert.equal(plural(1, 'photo'), '1 photo')
  assert.equal(plural(203, 'photo'), '203 photos')
})

/** Sizes keep a space before the unit. */
test('sizes put a space before the unit', () => {
  assert.equal(humanizeBytes(512), '512 B')
  assert.equal(humanizeBytes(468787), '457.8 KB')
  assert.equal(humanizeBytes(943718), '0.9 MB')
})

/** Group queries read as their group; other queries stay as typed. */
test('query labels name the group', () => {
  for (const [query, expected] of [
    ['(year:2026) (path:"cars")', 'Year 2026 · Folder cars'],
    ['tag:holiday', 'Tag holiday'],
    ["path = 'Trips/Summer'", 'Folder Trips/Summer'],
    ['year:2024', 'Year 2024'],
    ['dog and cat', 'dog and cat'],
    ['(year:2026) and (tag:x)', '(year:2026) and (tag:x)'],
    ['year:2024 tag:x', 'year:2024 tag:x'],
    ['path:"a" tag:"b"', 'path:"a" tag:"b"'],
    ['path:"My trips"', 'Folder My trips'],
  ]) {
    assert.equal(queryLabel(query), expected)
  }
})
