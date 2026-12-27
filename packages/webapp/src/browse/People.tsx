import { useLayoutEffect, useRef, useState } from 'react'
import { href } from '../history'
import { useAppContext } from '../AppContext'
import type { BrowseGroup } from '../api/models'
import { photosPath } from '../routes'
import { toAbsoluteUrl } from '../utils/toAbsoluteUrl'
import { getHigherPreviewUrl } from '../utils/preview'
import { plural } from '../utils/format'
import { PersonMerge, type usePersonMerge } from './PersonMerge'
import { SiteFooter } from './SiteFooter'
import { useBrowse } from './useBrowse'

/** Everyone in one grid of faces, over all years, in the server's order. */
export function People({merge}: {merge: ReturnType<typeof usePersonMerge>}) {
  const {position, go, finishRestore} = useAppContext()
  const [offset, setOffset] = useState(position?.sectionOffset || 0)
  const {data, error, retry} = useBrowse('people', 'all', offset)
  const ref = useRef<HTMLDivElement>(null)
  const shown = useRef<number | null>(null)
  const groups = data?.groups ?? []
  const withPeople = groups.find(group => group.kind !== 'person')
  const people = groups.filter(group => group.kind === 'person')
  const selected = merge.canMerge ? merge.selected : undefined

  useLayoutEffect(() => {
    if (!data || shown.current === data.offset) return
    const node = ref.current!
    if (shown.current !== null) {
      node.scrollTo(0, 0)
      node.querySelector<HTMLElement>('.people-grid > *')?.focus({preventScroll: true})
    } else if (position) {
      node.scrollTop = position.scroll.sections ?? 0
      node.querySelector<HTMLElement>(`[data-group="${CSS.escape(position.focus)}"]`)?.focus({preventScroll: true})
      finishRestore()
    }
    shown.current = data.offset
  }, [data])

  const open = (group: BrowseGroup) => ({'data-group': group.key, href: href(photosPath(group.query)),
    onClick: (event: React.MouseEvent) => { event.preventDefault(); go(photosPath(group.query)) }})

  return <div ref={ref} className="year-sections people" data-position="sections" data-offset={offset}>
    <div className="people-bar">
      {withPeople && !selected &&
        <a {...open(withPeople)}>{withPeople.title} <small>{withPeople.count.toLocaleString()}</small></a>}
      {/* A merged person is undone on their page; here only a merge that no card shows. */}
      <PersonMerge merge={merge} choosable={people.length > 1}
        merges={data?.merges?.filter(merge => !people.some(person => person.key === `person:${merge.id}`))} />
    </div>
    {data?.notice && <p role="status" className="search-notice">{data.notice}</p>}
    {error && <p role="alert">{error} <button onClick={retry}>Retry</button></p>}
    {offset > 0 && <button onClick={() => setOffset(Math.max(0, offset - 48))}>Previous people</button>}
    <div className="people-grid" aria-busy={!data && !error}>
      {!data && !error && Array.from({length: 12}, (_, index) => <span key={index} className="group-cover face" />)}
      {people.map(person => {
        const marked = !!selected?.some(row => row.key === person.key)
        const Card = selected ? 'button' : 'a'
        const [number, noun] = plural(person.count, 'item').split(' ')
        return <Card key={person.key} className="group-card" {...selected ? {
          'data-group': person.key, 'aria-pressed': marked, disabled: !marked && selected.length === 2,
          onClick: () => merge.selectPerson(person),
        } : open(person)}>
          <span className="group-cover face">{(person.face || person.covers[0]) && <img alt="" loading="lazy"
            src={person.face ? toAbsoluteUrl(`files/faces/${person.face}`)
              : getHigherPreviewUrl(person.covers[0].previews, 320) || undefined} />}</span>
          <strong className={person.title === 'Unnamed person' ? 'sr-only' : undefined}>{person.title}</strong>{' '}
          <small>{number}<span className="sr-only"> {noun}</span></small>
        </Card>
      })}
    </div>
    {data && !data.total && <p>No photos in this category</p>}
    {!!data?.total && !people.length &&
      <p>A person gets a card here with a clear face in three photos, or with a name.</p>}
    {data && (data.offset + groups.length < data.total
      ? <button onClick={() => setOffset(offset + 48)}>Next people</button> : <SiteFooter />)}
  </div>
}
