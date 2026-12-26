import { useEffect, useLayoutEffect, useRef, useState } from 'react'
import { href } from '../history'
import { useAppContext } from '../AppContext'
import { followUser } from '../api/api'
import type { BrowseRow } from '../api/models'
import { photosPath, viewerPath } from '../routes'
import { getHigherPreviewUrl } from '../utils/preview'
import { toAbsoluteUrl } from '../utils/toAbsoluteUrl'
import { plural, tagNames } from '../utils/format'
import { Icon } from '../navbar/Icon'
import { useBrowse } from './useBrowse'

interface RailProps {
  category: string
  section: BrowseRow
  active: boolean
  selected?: BrowseRow[]
  selectPerson: (person: BrowseRow) => void
  restoreFocus: boolean
}

export function Rail({category, section, active, restoreFocus, selected, selectPerson}: RailProps) {
  const {go, position, finishRestore, refresh, refreshAll} = useAppContext()
  const user = window.__homeGallery?.user
  const similar = category.startsWith('similar:')
  const [followError, setFollowError] = useState('')
  const [followed, setFollowed] = useState(() => !!user?.follows?.includes(section.key))
  function follow(username: string, checked: boolean) {
    setFollowError('')
    setFollowed(checked)
    followUser(username, checked).then(() => {
      const others = (user!.follows ?? []).filter(name => name !== username)
      user!.follows = checked ? [...others, username] : others
      refreshAll()
    }).catch(reason => {
      setFollowed(!checked)
      setFollowError(reason.message)
    })
  }
  const ref = useRef<HTMLDivElement>(null)
  const key = `rail:${section.key}`
  const saved = position?.rails[key]
  const [offset, setOffset] = useState(() => {
    if (saved) return Math.floor(saved.offset / 48) * 48
    const left = position?.scroll[key] || 0
    const width = category === 'users' ? 192 + (window.innerWidth < 768 ? 12 : 16) :
      window.innerWidth < 768 ? (window.innerWidth - 32) * .82 + 12 : 276
    return Math.max(0, Math.floor(left / width / 48) * 48)
  })
  const total = useRef(0)
  const step = useRef(276)
  const measured = useRef({width: 0, index: 0})
  const [layout, setLayout] = useState({step: 276, overflow: false})
  const restored = useRef(false)
  const lastRefresh = useRef(refresh)
  if (lastRefresh.current !== refresh) {
    restored.current = false
    lastRefresh.current = refresh
  }
  const pendingLeft = useRef<number | null>(null)
  const {data, error, retry} = useBrowse(category, section.key, offset, active,
    !restored.current ? saved?.key || '' : '')
  useEffect(() => {
    if (!active) restored.current = false
  }, [active])
  if (data) total.current = data.total
  const title = section.key.startsWith('tag:') ? tagNames()(section.title) : section.title
  const tagName = tagNames(data?.groups?.filter(group => group.kind === 'tag').map(group => group.title))
  const unit = data?.groups?.[0]?.kind === 'photo' ? 'photos' : 'groups'

  function measure(node: HTMLDivElement) {
    const card = node.querySelector<HTMLElement>('.group-card')
    if (!card) return
    const prior = step.current
    const resized = measured.current.width !== node.clientWidth
    const index = resized ? measured.current.index : Math.round(node.scrollLeft / prior)
    step.current = card.getBoundingClientRect().width + (window.innerWidth < 768 ? 12 : 16)
    if (prior === step.current && resized) node.scrollLeft = index * step.current
    measured.current.width = node.clientWidth
    measured.current.index = index
    const overflow = node.scrollWidth > node.clientWidth + 2
    setLayout(previous => previous.step === step.current && previous.overflow === overflow
      ? previous : {step: step.current, overflow})
  }

  function restorePendingScroll(node: HTMLDivElement) {
    const left = pendingLeft.current
    if (left == null || !data || data.offset !== offset) return
    const next = Math.max(0, Math.floor(left / step.current) - 2)
    if (next < offset || next >= offset + 40) {
      setOffset(next)
    } else {
      node.scrollLeft = left
      pendingLeft.current = null
      node.style.scrollSnapType = ''
    }
  }

  function restoreSavedScroll(node: HTMLDivElement) {
    if (restored.current || !data) return
    if (saved) {
      if (data.offset !== offset) setOffset(data.offset)
      const index = data.groups?.findIndex(group => group.key === saved.key) ?? -1
      const cardOffset = index >= 0 ? data.offset + index : saved.offset
      node.scrollLeft = cardOffset * step.current - saved.delta
    }
    if (restoreFocus) {
      const cards = Array.from(node.querySelectorAll<HTMLElement>('[data-group]'))
      const index = Math.max(0, Math.min(cards.length - 1, (saved?.offset || 0) - data.offset))
      const card = cards.find(card => card.dataset.group === position?.focus) || cards[index]
      if (card && card !== document.activeElement) {
        card.focus({preventScroll: true})
        card.scrollIntoView({block: 'nearest', inline: 'nearest'})
      }
    }
    restored.current = true
    if (restoreFocus) finishRestore()
  }

  useLayoutEffect(() => {
    const node = ref.current!
    measure(node)
    const observer = new ResizeObserver(() => measure(node))
    observer.observe(node)
    restorePendingScroll(node)
    restoreSavedScroll(node)
    return () => observer.disconnect()
  }, [data])
  useLayoutEffect(() => {
    const node = ref.current!
    node.scrollLeft = measured.current.index * layout.step
    if (pendingLeft.current != null) pendingLeft.current = node.scrollLeft
  }, [layout.step])
  function shift(direction: number) {
    const node = ref.current!
    const cards = Math.max(1, Math.floor(node.clientWidth / step.current))
    node.scrollLeft = Math.max(0, Math.round(node.scrollLeft / step.current) *
      step.current + direction * cards * step.current)
  }

  function scroll(node: HTMLDivElement) {
    if (node.clientWidth !== measured.current.width || layout.step !== step.current) return
    const left = node.scrollLeft
    measured.current.index = Math.round(left / step.current)
    if (pendingLeft.current != null) {
      pendingLeft.current = left
      return
    }
    const next = Math.max(0, Math.floor(left / step.current) - 2)
    if (next < offset || next >= offset + 40) {
      pendingLeft.current = left
      node.style.scrollSnapType = 'none'
      setOffset(next)
    }
  }
  return <>
    <div className="rail-heading">
      {category === 'users' ? <>
        <div className="user-identity">
          {section.cover && <img className="avatar"
            src={toAbsoluteUrl(`files/${section.cover}`)} alt="" />}
          <div>
            <h2>{section.title}</h2>
            <span>{plural(section.count, 'tagged photo')}</span>
          </div>
        </div>
        {section.key !== user?.username && <label>
          <input type="checkbox" checked={followed} aria-label={`Show tags for ${section.title}`}
            onChange={event => follow(section.key, event.target.checked)} /> Show tags
        </label>}
      </> : <>
        <h2>{title}</h2>
        <span>{plural(section.count, 'item')}</span>
        {(similar || category === 'stories') && <a href={href(photosPath(section.query))}
          aria-label={`Open all ${section.count} from ${title}`}
          onClick={event => { event.preventDefault(); go(photosPath(section.query)) }}>Open all</a>}
      </>}
      {followError && <span role="alert">{followError}</span>}
      {layout.overflow && <div className="rail-buttons"><button className="icon"
        aria-label={`Previous ${unit} in ${title}`}
        title={`Previous ${unit} in ${title}`} onClick={() => shift(-1)}>
        <Icon name="back" /></button>
      <button className="icon" aria-label={`Next ${unit} in ${title}`} title={`Next ${unit} in ${title}`}
        onClick={() => shift(1)}><Icon name="next" /></button></div>}
    </div>
    {error && <p role="alert">{error} <button onClick={retry}>Retry</button></p>}
    <div ref={ref} className="group-rail" data-position={key} aria-label={`${title} groups`}
      onScroll={event => scroll(event.currentTarget)}>
      <div className="rail-space" style={{width: (data?.offset ?? offset) * layout.step}} />
      {data?.groups?.map((group, index) => {
        const cover = group.covers[0]
        const size = group.covers.length > 1 ? 320 : 512
        const selectable = selected !== undefined && group.kind === 'person'
        const marked = !!selected?.some(row => row.key === group.key)
        const Card = selectable ? 'button' : 'a'
        const photo = group.kind === 'photo'
        const name = section.key.startsWith('tag:') ? title : group.kind === 'tag' ? tagName(group.title) : group.title
        const to = photo ? viewerPath(group.key, group.query) : photosPath(group.query)
        return <Card className="group-card" key={group.key} data-group={group.key}
          data-offset={data.offset + index}
          href={selectable ? undefined : href(to)}
          aria-label={photo ? `Open photo ${data.offset + index + 1} from ${name}` : undefined}
          aria-pressed={selectable ? marked : undefined}
          disabled={selectable && !marked && selected.length === 2}
          onClick={event => {
            event.preventDefault()
            if (selectable) selectPerson(group)
            else go(to)
          }}>
          {group.face ? <div className="group-cover face" style={{
            backgroundImage: cover ? `url(${toAbsoluteUrl(`files/${cover.previews.at(-1)}`)})` : undefined,
            backgroundSize: group.face.size, backgroundPosition: group.face.position,
          }} /> : <div className="group-cover" data-count={group.covers.length}>
            {group.covers.map(cell => <img key={cell.id} data-id={cell.id} alt="" loading="lazy"
              src={getHigherPreviewUrl(cell.previews, size) || undefined} />)}</div>}
          {!photo && <><strong>{name}</strong>{' '}
            <small>{group.kind === 'folder' ? 'Folder · ' : group.kind === 'tag' ? 'Tag · ' : ''}
              {plural(group.count, 'item')}</small></>}
        </Card>
      })}
      {!data && !error && <div className="group-card"><div className="group-cover" />
        <span role="status" className={similar ? 'sr-only' : undefined}>Loading groups…</span></div>}
      <div className="rail-space" style={{width: data ?
        Math.max(0, data.total - data.offset - (data.groups?.length || 0)) * layout.step :
        Math.max(0, total.current - offset - 1) * layout.step}} />
    </div>
  </>
}
