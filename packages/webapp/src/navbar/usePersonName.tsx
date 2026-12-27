import { useRef, useState } from 'react'
import { useAppContext } from '../AppContext'
import { pushEvent, search } from '../api/api'
import type { Item } from '../api/models'
import { navigate, useLocation } from '../history'
import { createUuid } from '../panels/useTagWrites'
import { isNamedList, photosPath } from '../routes'

const tagQuery = (name: string) => `tag:${JSON.stringify(`person/${name}`)}`

const isNameTag = (tag: string, name: string) =>
  /^person\//i.test(tag) && tag.slice(7).trim().toLowerCase() === name.toLowerCase()

/** Every photo that one of the queries finds, however many pages that takes. */
async function allPhotos(queries: string[]) {
  const photos = new Map<string, Item>()
  for (const query of new Set(queries)) {
    for (let offset = 0, total = 1; offset < total; offset += 1000) {
      const page = await search(query, offset, '', undefined, 1000)
      total = page.total
      for (const item of page.items) photos.set(item.id, item)
    }
  }
  return [...photos.values()]
}

/** A person list's title, which gives or changes the name on all their photos, and why that failed. */
export function usePersonName() {
  const {route, page, hold, handOver} = useAppContext()
  const location = useLocation()
  const here = useRef(location.key)
  here.current = location.key
  const [saving, setSaving] = useState(false)
  const [failed, setFailed] = useState({at: '', reason: ''})

  async function rename() {
    const old = page.name
    const name = window.prompt('Name this person', old ?? '')?.trim()
    if (!name || name === old) return
    setSaving(true)
    setFailed({at: '', reason: ''})
    let release
    try {
      // A name that others carry joins them for good, so it is asked first.
      if (name.toLowerCase() !== old?.toLowerCase() && (await search(tagQuery(name), 0, '', undefined, 1)).total &&
        !window.confirm(`There is already a ${name}. Put both on one card? This cannot be undone.`)) return
      const photos = await allPhotos(old ? [route.query, tagQuery(old)] : [route.query])
      const spellings = new Set(old ? photos.flatMap(item => item.tags?.filter(tag => isNameTag(tag, old)) ?? []) : [])
      release = isNamedList(route.query) ? hold() : undefined
      // The removal comes first: after the new tag it would also remove a new spelling.
      await pushEvent({type: 'userAction', id: createUuid(), targetIds: photos.map(item => item.id),
        actions: [...[...spellings].map(value => ({action: 'removeTag' as const, value})),
          {action: 'addTag', value: `person/${name}`}]})
      // The old name's list is empty now. Somebody who went elsewhere stays there.
      if (release && here.current === location.key) {
        handOver(tagQuery(name))
        navigate(photosPath(tagQuery(name)), {replace: true, state: location.state})
      }
    } catch (reason) {
      setFailed({at: location.key, reason: reason instanceof TypeError
        ? 'No connection. Try again.' : (reason as Error).message})
    } finally {
      release?.()
      setSaving(false)
    }
  }

  return {
    button: <button className={page.name ? 'name-person named' : 'name-person'} disabled={saving}
      title={page.name && 'Rename'} onClick={() => void rename()}>
      <span className="title-text">{page.name ?? 'Name this person'}</span></button>,
    error: failed.at === location.key &&
      <p role="alert" className="search-notice">The name was not saved. {failed.reason}</p>,
  }
}
