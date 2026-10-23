import { useState } from 'react'

export function useSingleView() {
  const [preferences, setPreferences] = useState(() => {
    try {
      const state = JSON.parse(localStorage.getItem('gallery-single-view') || '{}').state
      return {showAnnotations: state?.debugAnnotations === true,
        reduceMotion: state?.reduceMotion !== false, toolLabels: state?.toolLabels !== false,
        personalTags: state?.personalTags === true}
    } catch {
      return {showAnnotations: false, reduceMotion: true, toolLabels: true, personalTags: false}
    }
  })
  function save(next: typeof preferences) {
    setPreferences(next)
    localStorage.setItem('gallery-single-view', JSON.stringify({state: {
      debugAnnotations: next.showAnnotations, reduceMotion: next.reduceMotion,
      toolLabels: next.toolLabels, personalTags: next.personalTags}, version: 0}))
  }
  return {...preferences,
    setShowAnnotations: (show: boolean) => save({...preferences, showAnnotations: show}),
    setReduceMotion: (reduce: boolean) => save({...preferences, reduceMotion: reduce}),
    setToolLabels: (toolLabels: boolean) => save({...preferences, toolLabels}),
    setPersonalTags: (personalTags: boolean) => save({...preferences, personalTags})}
}
