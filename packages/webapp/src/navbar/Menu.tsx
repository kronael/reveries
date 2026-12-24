import { useEffect, useRef } from 'react'
import { useAppContext } from '../AppContext'
import { photosPath } from '../routes'
import { toAbsoluteUrl } from '../utils/toAbsoluteUrl'
import { Icon } from './Icon'
import { createUuid } from '../panels/useTagWrites'

export function Menu() {
  const {route, config, page, panel, disabled, editable, openPanel, go, startSelection,
    tagWrites, sendTag, menu, setMenu, showAnnotations, setShowAnnotations,
    reduceMotion, setReduceMotion, toolLabels, setToolLabels} = useAppContext()
  const user = window.__homeGallery?.user
  const shareSession = window.__homeGallery?.shareSession
  const label = route.home ? 'Settings' : 'Actions'
  const ref = useRef<HTMLDivElement>(null)
  function name() {
    setMenu(false)
    const name = window.prompt('Name this person')?.trim()
    if (!name) return
    void sendTag({type: 'userAction', id: createUuid(),
      targetIds: page.items.map(item => item.id),
      actions: [{action: 'addTag', value: `person/${name}`}]})
  }
  useEffect(() => {
    if (!menu) return
    const close = (event: PointerEvent) => {
      if (!ref.current?.contains(event.target as Node)) setMenu(false)
    }
    document.addEventListener('pointerdown', close)
    return () => document.removeEventListener('pointerdown', close)
  }, [menu])
  const tagChanges = editable && tagWrites.length > 0 &&
    <button onClick={() => openPanel('tag')}>Tag changes ({tagWrites.length})</button>
  return <div className="menu" ref={ref}
    onBlur={event => { if (event.relatedTarget && !ref.current?.contains(event.relatedTarget)) setMenu(false) }}>
    <button className="icon" aria-label={label} title={label} aria-expanded={menu}
      onClick={() => { if (panel === 'search') openPanel(null, true); setMenu(!menu) }}>{route.home && user?.picture
        ? <img className="avatar" src={toAbsoluteUrl(`files/${user.picture}`)} alt="" />
        : <Icon name={route.home ? 'settings' : 'more'} />}</button>
    {menu && <div className="menu-actions" role="group" aria-label="Actions">
      {route.home ? <>{tagChanges}{user && <a href={toAbsoluteUrl('auth/')}>Account</a>}
        {user && !shareSession && <button onClick={() => go('/browse/users')}>Users</button>}
        {user?.admin && !shareSession && <a href={toAbsoluteUrl('admin/')}>Admin</a>}
        {shareSession && <form method="post" action={toAbsoluteUrl('auth/logout')}>
          <button type="submit">Sign out</button></form>}
        <label><input type="checkbox" checked={!reduceMotion}
        onChange={event => setReduceMotion(!event.target.checked)} /> Animations</label>
        <label><input type="checkbox" checked={toolLabels}
          onChange={event => setToolLabels(event.target.checked)} /> Tool labels</label>
        <button onClick={() => openPanel('help')}>Shortcuts</button>
        {!shareSession && <button onClick={() => go('/plugin-status')}>Plugins</button>}
        <details open><summary>Debug</summary>
        {!disabled('annotation') && <label><input type="checkbox" checked={showAnnotations}
          onChange={event => setShowAnnotations(event.target.checked)} /> Show annotations</label>}
      </details></> : <>
        {tagChanges}
        {editable && route.name !== 'map' && !route.category && page.total > 0 &&
          <button onClick={startSelection}>Select photos</button>}
        {editable && page.nameable && <button onClick={name}>Name this person</button>}
        {route.name !== 'map' && !route.category && page.total > 0 &&
          config.sources?.some(source => source.downloadable) &&
          <a href={`api/zip?${new URLSearchParams({q: route.query})}`} download>
            Download album</a>}
        {!disabled('map') && <button onClick={() => {
          openPanel(null)
          go(route.name === 'map' ? photosPath(route.query) : `/map?${new URLSearchParams({q: route.query})}`)
        }}>{route.name === 'map' ? 'View photos' : 'Open map'}</button>}
      </>}
    </div>}
  </div>
}
