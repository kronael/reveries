import { useState } from 'react'

export function useSingleView() {
  const [preferences, setPreferences] = useState(() => {
    try {
      const {state, version} = JSON.parse(localStorage.getItem('gallery-single-view') || '{}')
      return {showAnnotations: state?.debugAnnotations === true,
        // Version 0 saved it with every other setting, chosen or not.
        reduceMotion: version !== 0 && state?.reduceMotion === true, toolLabels: state?.toolLabels !== false,
        personalTags: state?.personalTags === true}
    } catch {
      return {showAnnotations: false, reduceMotion: false, toolLabels: true, personalTags: false}
    }
  })
  function save(next: typeof preferences) {
    setPreferences(next)
    localStorage.setItem('gallery-single-view', JSON.stringify({state: {
      debugAnnotations: next.showAnnotations, reduceMotion: next.reduceMotion,
      toolLabels: next.toolLabels, personalTags: next.personalTags}, version: 1}))
  }
  return {...preferences,
    setShowAnnotations: (show: boolean) => save({...preferences, showAnnotations: show}),
    setReduceMotion: (reduce: boolean) => save({...preferences, reduceMotion: reduce}),
    setToolLabels: (toolLabels: boolean) => save({...preferences, toolLabels}),
    setPersonalTags: (personalTags: boolean) => save({...preferences, personalTags})}
}
