import { useEffect, useRef, useState } from 'react'
import { navigate, type Location } from './history'
import { photosPath, searchPath, type routeOf } from './routes'

export interface SearchDraft {
  draft: string
  submitted: string
}

export function useSearchDraft(
  location: Location,
  route: ReturnType<typeof routeOf>,
  position: SearchDraft | undefined,
  go: (path: string) => void,
  save: () => void,
  showSearch: () => void,
  closePanel: () => void,
) {
  const [searchText, setSearchText] = useState(route.query)
  const saved = useRef({draft: route.query, submitted: route.name === 'search' ? route.query : ''})

  function setDraft(draft: string) {
    saved.current.draft = draft
    setSearchText(draft)
  }

  function restoreDraft({draft, submitted}: SearchDraft) {
    saved.current.submitted = submitted
    setDraft(draft)
  }

  useEffect(() => {
    if (!position && route.name === 'search' && route.query !== saved.current.submitted) {
      restoreDraft({draft: route.query, submitted: route.query})
    }
  }, [location.key])

  function searchHome() {
    const {draft, submitted} = saved.current
    setSearchText(draft)
    showSearch()
    const path = searchPath(submitted)
    if (!route.home) go(path)
    else if (submitted && route.query !== submitted) {
      save()
      navigate(path, {replace: true, state: location.state})
    }
  }

  function submit(query: string) {
    closePanel()
    if (route.name === 'search') saved.current.draft = route.query
    go(query ? searchPath(query) : photosPath(''))
    restoreDraft({draft: query, submitted: query})
  }

  return {saved, restoreDraft, searchText, setSearchText: setDraft, searchHome, submit}
}
