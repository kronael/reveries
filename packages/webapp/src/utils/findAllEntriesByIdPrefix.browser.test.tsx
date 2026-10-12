import { describe, expect, it } from 'vitest'

import { imageEntry } from '../test/fixtures'
import { findAllEntriesByIdPrefix } from './findAllEntriesByIdPrefix'

describe('id prefix lookup', () => {
  const entries = ['1000', '2000', '3000'].map(id => imageEntry({id}))

  for (const prefix of ['4', 'ffff', '30001', '9']) {
    it.fails(`RV153: returns [] for an absent prefix sorting after every id: ${prefix}`, () => {
      expect(findAllEntriesByIdPrefix(entries, prefix)).toEqual([])
    })
  }

  it.fails('RV153: returns [] for a one entry list and a non matching prefix', () => {
    expect(findAllEntriesByIdPrefix([imageEntry({id: '1000'})], '2')).toEqual([])
  })
})
