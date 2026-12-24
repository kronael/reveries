import { useEffect, useRef } from 'react'
import { useAppContext } from '../AppContext'
import { photosPath } from '../routes'
import { toAbsoluteUrl } from '../utils/toAbsoluteUrl'
import { Icon } from './Icon'
import { createUuid } from '../panels/useTagWrites'

export function Menu({tab = false}: {tab?: boolean}) {
  const {route, config, page, panel, disabled, editable, openPanel, go, startSelection,
    tagWrites, sendTag, menu, setMenu, showAnnotations, setShowAnnotations,
    reduceMotion, setReduceMotion, toolLabels, setToolLabels} = useAppContext()
  const user = window.__homeGallery?.user
  const shareSession = window.__homeGallery?.shareSession
  const place = tab ? 'tab' : 'bar'
  const open = menu === place
  const settings = tab || route.home && !route.query
  const label = settings ? 'Settings' : 'Actions'
  const ref = useRef<HTMLDivElement>(null)
  function name() {
    setMenu('')
    const name = window.prompt('Name this person')?.trim()
    if (!name) return
    void sendTag({type: 'userAction', id: createUuid(),
      targetIds: page.items.map(item => item.id),
      actions: [{action: 'addTag', value: `person/${name}`}]})
  }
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
  const tagChanges = editable && tagWrites.length > 0 &&
    <button onClick={() => openPanel('tag')}>Tag changes ({tagWrites.length})</button>
  return <div className={`menu ${settings && !tab ? 'in-tabs' : ''}`} ref={ref}
    onBlur={event => { if (open && event.relatedTarget && !ref.current?.contains(event.relatedTarget)) setMenu('') }}>
    <button className={tab ? undefined : 'icon'} aria-label={label} title={label} aria-expanded={open}
      onClick={() => { if (panel === 'search') openPanel(null, true); setMenu(open ? '' : place) }}>{settings && user?.picture
        ? <img className="avatar" src={toAbsoluteUrl(`files/${user.picture}`)} alt="" />
        : <Icon name={settings ? 'settings' : 'more'} />}{tab && label}</button>
    {open && <><div className="menu-backdrop" onClick={dismiss} />
    <div className="menu-actions" role="group" aria-label={label}>
      {settings ? <>{tagChanges}{user && <a href={toAbsoluteUrl('auth/')}>Account</a>}
        {user && !shareSession && <button onClick={() => go('/browse/users')}>Users</button>}
        {user?.admin && !shareSession && <a href={toAbsoluteUrl('admin/')}>Admin</a>}
        {user?.move && <button onClick={() => go(photosPath('path:"Trash"'))}>Trash</button>}
        {shareSession && <form method="post" action={toAbsoluteUrl('auth/logout')}>
          <button type="submit">Sign out</button></form>}
        <label><input type="checkbox" checked={!reduceMotion}
        onChange={event => setReduceMotion(!event.target.checked)} /> Animations</label>
        <label><input type="checkbox" checked={toolLabels}
          onChange={event => setToolLabels(event.target.checked)} /> Tool labels</label>
        <button onClick={() => openPanel('help')}>Shortcuts</button>
        {!shareSession && <button onClick={() => go('/plugin-status')}>Plugins</button>}
        <a href={toAbsoluteUrl('about')}>About</a>
        {!disabled('annotation') && <details><summary>Debug</summary>
          <label><input type="checkbox" checked={showAnnotations}
            onChange={event => setShowAnnotations(event.target.checked)} /> Show annotations</label>
        </details>}</> : <>
        {tagChanges}
        {editable && route.name !== 'map' && !route.home && !route.category && page.total > 0 &&
          <button onClick={startSelection}>Select photos</button>}
        {editable && page.nameable && <button onClick={name}>Name this person</button>}
        {route.name !== 'map' && !route.category && page.total > 0 &&
          config.sources?.some(source => source.downloadable) &&
          <a href={`api/zip?${new URLSearchParams({q: route.query})}`} download>
            Download as ZIP</a>}
        {!disabled('map') && <button onClick={() => {
          openPanel(null)
          go(route.name === 'map' ? photosPath(route.query) : `/map?${new URLSearchParams({q: route.query})}`)
        }}>{route.name === 'map' ? 'View photos' : 'Open map'}</button>}
      </>}
    </div></>}
  </div>
}
