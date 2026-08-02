import { create } from 'zustand'
import { persist } from 'zustand/middleware'

export interface Search {
  type: 'none' | 'year' | 'query' | 'similar' | 'faces'
  value?: any
  query?: string
}

export interface SearchStore {
  query: Search
  error?: string
  search: (query: Search) => void
  setError: (error?: string) => void
}

export const useSearchStore = create<
  SearchStore,
  [
    ["zustand/persist", SearchStore]
  ]
  >(
  persist((set, get) => ({
    query: { type: 'none' },

    search: (query: Search) => {
      set((state) => ({...state, query, error: undefined}))
    },
    setError: (error?: string) => set(state => ({...state, error})),
  }), { name: 'gallery-search' })
)
