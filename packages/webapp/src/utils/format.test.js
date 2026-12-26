import assert from 'node:assert/strict'
import { test } from 'vitest'

import {
  countLabel, formatDay, formatDayTime, formatMonth, humanizeBytes, humanizeDuration, plural, tagName,
} from './format.ts'

/** A date that does not parse shows as written. */
test('a malformed date is returned as written', () => {
  assert.equal(formatDay('not-a-date'), 'not-a-date')
  assert.equal(formatDayTime('not-a-date'), 'not-a-date')
  assert.equal(formatDay(''), '')
})

/** A day and a month read one way, whatever the language of the browser. */
test('days and months are written in English', () => {
  assert.equal(formatDay('2024-02-12T12:00:00'), '12 February 2024')
  assert.equal(formatDayTime('2024-02-12T09:05:00'), 'Mon, 12 February 2024 at 9:05')
  assert.equal(formatMonth('2022-03'), 'March 2022')
  assert.equal(formatMonth(''), '')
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
    ['1.00 s', '00:01'],
    ['75.4 s', '01:15'],
  ]) {
    assert.equal(humanizeDuration(duration), expected)
  }
})

/** Invalid media durations throw an error. */
test('invalid media durations surface an error', () => {
  for (const duration of [-1, Infinity, NaN, '', 'bad', '01::02', '5 min', ' s']) {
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

/** Mixed results count items; a result of one kind keeps its noun. */
test('a mixed page counts items', () => {
  const page = (total, ...types) => ({total, items: types.map(type => ({type}))})
  assert.equal(countLabel(page(1, 'video')), '1 video')
  assert.equal(countLabel(page(2, 'video', 'video')), '2 videos')
  assert.equal(countLabel(page(2, 'video', 'image')), '2 items')
  assert.equal(countLabel(page(5, 'video')), '5 items')
  assert.equal(countLabel(page(5, 'image')), '5 items')
  assert.equal(countLabel(page(2, 'image', 'image')), '2 photos')
  assert.equal(countLabel(page(0)), '0 photos')
})

/** A trip and a person read by their name, an own tag names its user, anything else stays. */
test('a tag reads from itself alone', () => {
  for (const [tag, expected] of [
    ['journey/trip/Alps 2024', 'Alps 2024'],
    ['person/Anna', 'Anna'],
    ['@babi/Zahrada', 'Zahrada · babi'],
    ['@babi/person/Anna', 'person/Anna · babi'],
    ['journey/hike/Alps', 'journey/hike/Alps'],
    ['person/', 'person/'],
    ['sea', 'sea'],
  ]) {
    assert.equal(tagName(tag), expected)
  }
})
