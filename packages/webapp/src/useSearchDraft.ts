import { useEffect, useRef, useState } from 'react'
import { photosPath, searchPath, type routeOf } from './routes'

export interface SearchDraft {
  draft: string
  submitted: string
}

export function useSearchDraft(
  locationKey: string,
  route: ReturnType<typeof routeOf>,
  position: SearchDraft | undefined,
  go: (path: string) => void,
  showSearch: () => void,
  closePanel: () => void,
) {
  const [searchText, setSearchText] = useState(route.query)
  const saved = useRef({draft: route.query, submitted: route.search ? route.query : ''})

  function setDraft(draft: string) {
    saved.current.draft = draft
    setSearchText(draft)
  }

  function restoreDraft({draft, submitted}: SearchDraft) {
    saved.current.submitted = submitted
    setDraft(draft)
  }

  useEffect(() => {
    if (!position && route.search && route.query !== saved.current.submitted)
      restoreDraft({draft: route.query, submitted: route.query})
  }, [locationKey])

  function searchHome() {
    setSearchText(saved.current.draft)
    showSearch()
    if (!route.search) go(searchPath(saved.current.submitted))
  }

  function submit(query: string) {
    closePanel()
    if (route.search) saved.current.draft = route.query
    go(query ? searchPath(query) : photosPath(''))
    restoreDraft({draft: query, submitted: query})
  }

  return {saved, restoreDraft, searchText, setSearchText: setDraft, searchHome, submit}
}
