import { useEffect, useRef, useState } from 'react'
import { useAppContext } from '../AppContext'
import { changePersonMerge } from '../api/api'
import { photosPath } from '../routes'
import { toAbsoluteUrl } from '../utils/toAbsoluteUrl'
import { Icon } from './Icon'

export function Menu({place}: {place: 'tab' | 'settings' | 'actions'}) {
  const {route, config, page, panel, editable, openPanel, go, startSelection,
    tagWrites, menu, setMenu, back, showAnnotations, setShowAnnotations,
    reduceMotion, setReduceMotion, toolLabels, setToolLabels} = useAppContext()
  const user = window.__homeGallery?.user
  const shareSession = window.__homeGallery?.shareSession
  const tab = place === 'tab'
  const open = menu === place
  const settings = place !== 'actions'
  const label = settings ? 'Settings' : 'Actions'
  const ref = useRef<HTMLDivElement>(null)
  const merged = user && editable && /\bperson:([\w-]+)/.exec(route.query)?.[1]
  const [failed, setFailed] = useState('')
  useEffect(() => {
    if (!open) return
    const close = (event: PointerEvent) => {
      if (!ref.current?.contains(event.target as Node)) setMenu('')
    }
    document.addEventListener('pointerdown', close)
    return () => document.removeEventListener('pointerdown', close)
  }, [open])
  function dismiss() {
    setMenu('')
    ref.current!.querySelector('button')!.focus()
  }
  return <div className="menu" ref={ref}
    onBlur={event => { if (open && event.relatedTarget && !ref.current?.contains(event.relatedTarget)) setMenu('') }}>
    <button className={tab ? undefined : 'icon'} aria-label={label} title={label} aria-expanded={open}
      onClick={() => { if (panel === 'search') openPanel(null, true); setMenu(open ? '' : place) }}>{settings && user?.picture
        ? <img className="avatar" src={toAbsoluteUrl(`files/${user.picture}`)} alt="" />
        : <Icon name={settings ? 'settings' : 'more'} />}{tab && label}</button>
    {open && <><div className="menu-backdrop" onClick={dismiss} />
    <div className="menu-actions" role="group" aria-label={label}>
      {editable && tagWrites.length > 0 &&
        <button onClick={() => openPanel('tag')}>Unsaved tags ({tagWrites.length})</button>}
      {settings ? <>{user && <a href={toAbsoluteUrl('auth/')}>Account</a>}
        {user && !shareSession && <button onClick={() => go('/browse/users')}>Users</button>}
        {user?.admin && !shareSession && <a href={toAbsoluteUrl('admin/')}>Admin</a>}
        {user?.move && <button onClick={() => go(photosPath('path:"Trash"'))}>Trash</button>}
        {shareSession && <form method="post" action={toAbsoluteUrl('auth/logout')}>
          <button type="submit">Sign out</button></form>}
        <label><input type="checkbox" checked={!reduceMotion}
        onChange={event => setReduceMotion(!event.target.checked)} /> Animations</label>
        <label><input type="checkbox" checked={toolLabels}
          onChange={event => setToolLabels(event.target.checked)} /> Names under buttons</label>
        <button className="help-button" onClick={() => openPanel('help')}>Shortcuts</button>
        {!shareSession && <button onClick={() => go('/plugin-status')}>Plugins</button>}
        <a href={toAbsoluteUrl('about')}>About</a>
        <details><summary>Advanced</summary>
          <label><input type="checkbox" checked={showAnnotations}
            onChange={event => setShowAnnotations(event.target.checked)} /> Show found faces and objects</label>
        </details></> : <>
        {editable && route.name !== 'map' && !route.search && !route.category && page.total > 0 &&
          <button onClick={startSelection}>Select photos</button>}
        {page.inviteFilter && page.total > 0 && route.name !== 'map' && !route.category &&
          <a href={toAbsoluteUrl(`admin/create-invite?${new URLSearchParams({filter: page.inviteFilter})}`)}>Invite people to these photos</a>}
        {route.name !== 'map' && !route.category && page.total > 0 && !page.inTrash &&
          config.sources?.some(source => source.downloadable) &&
          <button onClick={() => openPanel('zip')}>Download as ZIP</button>}
        {route.query && !page.story && page.total > 0 && (route.search || route.name === 'photos') &&
          !page.inTrash &&
          <button onClick={() => go(`/browse/stories?${new URLSearchParams({q: route.query})}`)}>Show as stories</button>}
        {merged && <button onClick={() => void changePersonMerge({undo: merged}).then(back)
          .catch(reason => setFailed(reason.message))}>Undo merge</button>}
        {merged && failed && <p role="alert">{failed}</p>}
        <button onClick={() => {
          openPanel(null)
          go(route.name === 'map' ? photosPath(route.query) : `/map?${new URLSearchParams({q: route.query})}`)
        }}>{route.name === 'map' ? 'Show photos' : 'Show on map'}</button>
      </>}
    </div></>}
  </div>
}
