import { useEffect, useState } from 'react'
import { useAppContext } from '../AppContext'
import { changePersonMerge } from '../api/api'
import type { BrowsePage, BrowseRow } from '../api/models'

export function usePersonMerge(category: string) {
  const {route, editable, refreshAll} = useAppContext()
  const [selected, setSelected] = useState<BrowseRow[]>()
  const [mergeError, setMergeError] = useState('')
  const [savingMerge, setSavingMerge] = useState(false)
  const canMerge = category === 'people' && editable && !!window.__homeGallery?.user
  useEffect(() => {
    setSelected(undefined)
    setMergeError('')
  }, [category, route.query])

  function selectPerson(person: BrowseRow) {
    setSelected(rows => rows?.some(row => row.key === person.key)
      ? rows.filter(row => row.key !== person.key) : [...rows || [], person].slice(0, 2))
  }

  async function saveMerge(change: Parameters<typeof changePersonMerge>[0]) {
    setSavingMerge(true)
    setMergeError('')
    try {
      await changePersonMerge(change)
      setSelected(undefined)
      refreshAll()
    } catch (reason) {
      setMergeError((reason as Error).message)
    } finally {
      setSavingMerge(false)
    }
  }

  return {canMerge, selected, setSelected, selectPerson, savingMerge, saveMerge, mergeError}
}

interface PersonMergeProps {
  merge: ReturnType<typeof usePersonMerge>
  merges: BrowsePage['merges']
  choosable: boolean // there are two cards to merge
}

export function PersonMerge({merge, merges, choosable}: PersonMergeProps) {
  const {canMerge, selected, setSelected, savingMerge, saveMerge, mergeError} = merge
  if (!canMerge) return null
  return <div className="person-merge">
    {selected ? <>
      <span role="status">{selected.length ? `${selected.length} of 2` : 'Choose two cards of one person'}</span>
      <button className="primary" disabled={selected.length !== 2 || savingMerge}
        onClick={() => saveMerge({left: selected[0].key, right: selected[1].key})}>
        Merge
      </button>
      <button disabled={savingMerge} onClick={() => setSelected(undefined)}>Cancel</button>
    </> : choosable && <button onClick={() => setSelected([])}>Merge people</button>}
    {merges?.map(merge => <button key={merge.id} disabled={savingMerge}
      onClick={() => saveMerge({undo: merge.id})}>Undo merge · {merge.title}</button>)}
    {mergeError && <span role="alert">{mergeError}</span>}
  </div>
}
