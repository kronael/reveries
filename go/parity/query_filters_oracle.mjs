/**
 * Exercises the real exists and list filters.
 *
 * Each filter is built for a key and applied to every entry, and the messages
 * an unusable key reports are collected.
 *
 * The result is written to file descriptor 3.
 */
import { writeSync } from 'node:fs'

import { existsFnFilter } from '../../packages/query/dist/query/exists-filter.js'
import { inListFilter } from '../../packages/query/dist/query/in-list-filter.js'

const chunks = []
for await (const chunk of process.stdin) chunks.push(chunk)
const request = JSON.parse(Buffer.concat(chunks).toString('utf-8'))

const unknownExists = []
const unknownInList = []

const exists = []
const inList = []

for (const key of request.keys) {
  const existsAst = { key }
  existsFnFilter(existsAst, {
    queryErrorHandler: (_ast, _context, reason) => unknownExists.push(reason),
  })

  const listAst = { key, value: request.tags.map(value => ({ value })) }
  inListFilter(listAst, {
    queryErrorHandler: (_ast, _context, reason) => unknownInList.push(reason),
  })

  for (const entry of request.entries) {
    exists.push(!!existsAst.filter(entry))
    inList.push(!!listAst.filter(entry))
  }
}

writeSync(3, JSON.stringify({ exists, inList, unknownExists, unknownInList }))
