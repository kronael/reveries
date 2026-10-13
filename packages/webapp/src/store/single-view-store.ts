import { useState } from 'react'

export function useSingleView() {
  const [showAnnotations, setAnnotations] = useState(() => {
    try {
      return !!JSON.parse(localStorage.getItem('gallery-single-view') || '{}').state?.showAnnotations
    } catch {
      return false
    }
  })
  function setShowAnnotations(show: boolean) {
    setAnnotations(show)
    localStorage.setItem('gallery-single-view', JSON.stringify({state: {showAnnotations: show}, version: 0}))
  }
  return {showAnnotations, setShowAnnotations}
}
