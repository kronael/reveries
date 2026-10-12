import { create } from 'zustand'
import { subscribeWithSelector } from 'zustand/middleware'

import { type Entry } from './entry'

export type Id2EntryMap = {[key: string]: Entry}

export interface EntryStore {
  id2Entries: Id2EntryMap
  allEntries: Entry[]
  entries: Entry[]

  reset: () => void
  addEntries: (entries: Entry[]) => void
  setAllEntries: (entries: Entry[]) => void
  setEntries: (entries: Entry[]) => void
}

function indexEntries(entries: Entry[]) {
  const id2Entries: Id2EntryMap = entries.reduce((result, entry) => {
    result[entry.id] = entry
    return result
  }, {})
  const allEntries = Object.values(id2Entries) as Entry[]
  allEntries.sort((a: Entry, b: Entry) => a.id <= b.id ? -1 : 1)
  return {id2Entries, allEntries}
}

const slice = (set) => ({
  id2Entries: {},
  allEntries: [],
  entries: [],

  reset: () => set((state) => {
    return {
      ...state,
      id2Entries: {},
      allEntries: [],
      entries: []
    }
  }),
  addEntries: (entries: Entry[]) => set((state) => {
    if (!entries.length) {
      return state
    }
    const indexed = indexEntries(state.allEntries.concat(entries))
    return {
      ...state,
      ...indexed,
    }
  }),
  setAllEntries: (entries: Entry[]) => set((state) => {
    return {
      ...state,
      ...indexEntries(entries),
    }
  }),
  setEntries: (entries: Entry[]) => set((state) => ({...state, entries}))
})

export const useEntryStore = create<
  EntryStore,
  [
    ["zustand/subscribeWithSelector", never]
  ]
>(subscribeWithSelector<EntryStore>(slice))
