import { create } from 'zustand'
import { persist } from 'zustand/middleware'

export interface Search {
  type: 'none' | 'year' | 'query' | 'similar' | 'faces'
  value?: any
  query?: string
}

export type SearchErrorOwner = 'database' | 'search'

export interface SearchStore {
  query: Search
  error?: string
  errorOwner?: SearchErrorOwner
  search: (query: Search) => void
  setError: (error?: string, owner?: SearchErrorOwner) => void
}

export const useSearchStore = create<
  SearchStore,
  [
    ["zustand/persist", SearchStore]
  ]
  >(
  persist((set) => ({
    query: { type: 'none' },

    search: (query: Search) => {
      set((state) => {
        if (state.error !== undefined && state.errorOwner === 'database') {
          return {...state, query}
        }
        return {...state, query, error: undefined, errorOwner: undefined}
      })
    },
    setError: (error?: string, owner: SearchErrorOwner = 'search') => {
      set(state => {
        if (error === undefined) {
          if (state.error === undefined) return state
          if (owner === 'database' && state.errorOwner !== 'database') return state
          if (owner === 'search' && state.errorOwner === 'database') return state
          return {...state, error: undefined, errorOwner: undefined}
        }
        if (
          owner === 'search'
          && state.error !== undefined
          && state.errorOwner === 'database'
        ) {
          return state
        }
        return {...state, error, errorOwner: owner}
      })
    },
  }), { name: 'gallery-search' })
)
