/**
 * Exercises the real query filter utilities.
 *
 * The result is written to file descriptor 3.
 */
import { writeSync } from 'node:fs'

import {
  toLower,
  getDateByKey,
  matchNumber,
  matchFloat,
  matchDate,
  basename,
  dirname,
  ext,
} from '../../packages/query/dist/query/utils.js'

const wireNumber = value => {
  if (typeof value == 'undefined') return null
  if (Number.isNaN(value)) return 'NaN'
  if (value === Infinity) return 'Infinity'
  if (value === -Infinity) return '-Infinity'
  return value
}

const chunks = []
for await (const chunk of process.stdin) chunks.push(chunk)
const request = JSON.parse(Buffer.concat(chunks).toString('utf-8'))

const fields = []
for (const date of request.dates) {
  for (const key of request.dateKeys) {
    fields.push(wireNumber(getDateByKey(date, key)))
  }
}

writeSync(3, JSON.stringify({
  lowered: request.values.map(toLower),
  fields,
  matches: request.texts.map(text => ({
    number: !!matchNumber(text),
    float: !!matchFloat(text),
    date: !!matchDate(text),
  })),
  paths: request.paths.map(path => ({
    basename: basename(path),
    dirname: dirname(path),
    ext: ext(path),
  })),
}))
