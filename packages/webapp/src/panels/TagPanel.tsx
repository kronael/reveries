import { useState } from 'react'
import { useAppContext } from '../AppContext'
import { getHigherPreviewUrl } from '../utils/preview'
import { formatDay, plural, tagName } from '../utils/format'
import { useSuggestions } from './useSuggestions'
import { createUuid } from './useTagWrites'

export function TagPanel() {
  const {page, selected, route, fullEntry, tagWrites: chips, sendTag, saved,
    phone, personalTags, setPersonalTags} = useAppContext()
  const user = window.__homeGallery?.user
  const {data, error} = useSuggestions('', 1000)
  const [text, setText] = useState('')
  const targets = route.viewer ? fullEntry ? [fullEntry] : [] : page.items.filter(item => selected.has(item.id))
  const names = new Set(targets.flatMap(item => item.tags || []))
  const listed = data?.tags.map(row => row.name!) || []
  const ready = !!data || !!error
  const savedHere = saved && saved.targetIds.every(id =>
    targets.some(item => item.id === id))

  function commit(value: string, remove = false, personal = personalTags) {
    let name = value.trim()
    const targetIds = targets.filter(item => !remove || item.tags?.includes(name)).map(item => item.id)
    if (!name || !targetIds.length) return
    if (user && personal && !remove && !/^@[A-Za-z0-9._-]{1,64}\//.test(name))
      name = `@${user.username}/${name}`
    void sendTag({type: 'userAction', id: createUuid(), targetIds,
      actions: [{action: remove ? 'removeTag' : 'addTag', value: name}]})
  }

  function commitText(value: string) {
    for (const typed of new Set(value.split(',').map(name => name.trim()).filter(Boolean))) {
      // A listed tag is also picked as people read it; any other text is stored as typed.
      const known = !(user && personalTags) && listed.find(name => tagName(name) === typed)
      commit(known || typed)
    }
    setText('')
  }

  return <>
    <p>{route.viewer ? 'This photo' : `${plural(targets.length, 'photo')} selected`}</p>
    <div className="tag-targets" aria-label="Photos to tag">{targets.slice(0, 8).map(item =>
      <img key={item.id} src={getHigherPreviewUrl(item.previews, 80) || undefined} alt={formatDay(item.date)} />)}</div>
    <form className="tag-input" onSubmit={event => { event.preventDefault(); commitText(text) }}>
      <input aria-label="Add tag" placeholder="Add tag" autoFocus={!phone} value={text} disabled={!targets.length}
        list="tag-suggestions" onChange={event => {
          const value = event.target.value
          if (ready && value.includes(',')) commitText(value)
          else setText(value)
        }} />
      <button className="primary" type="submit" disabled={!ready || !targets.length || !text.trim()}>Add</button>
      <datalist id="tag-suggestions">{listed.map(name => <option key={name} value={name} label={tagName(name)} />)}</datalist>
    </form>
    {user && <><label className="personal-tags"><input type="checkbox" checked={personalTags}
      onChange={event => setPersonalTags(event.target.checked)} /> Add to my tags</label>
    <small>Keeps your tags out of everybody's albums. Others can turn them on in Settings, under Users.</small></>}
    {savedHere && <p role="status">{tagName(saved.actions[0].value)} {saved.actions[0].action === 'addTag'
      ? 'added to' : 'removed from'} {plural(saved.targetIds.length, 'photo')}.</p>}
    {!!chips.length && <section><h3>Not saved yet</h3><div className="chips">{chips.map(chip => {
      const {action, value} = chip.event.actions[0]
      return <div key={chip.event.id}>
        <button disabled={chip.sending} className={chip.error ? 'failed' : ''}
          onClick={() => void sendTag(chip.event)}>
          {chip.error ? 'Retry ' : ''}{action === 'addTag' ? 'adding' : 'removing'} {tagName(value)}{' '}
          {action === 'addTag' ? 'to' : 'from'} {plural(chip.event.targetIds.length, 'photo')}
        </button>
        {chip.error && <p role="alert">{chip.error}</p>}</div>
    })}</div></section>}
    {!names.size && !!targets.length &&
      <p>No tags on {targets.length === 1 ? 'this photo' : 'these photos'} yet.</p>}
    {!!names.size && <section><h3>Current tags</h3><div className="chips">{[...names].map(name => {
      const count = targets.filter(item => item.tags?.includes(name)).length
      return <span key={name}>{tagName(name)} {count < targets.length && `${count} of ${targets.length}`}
        <button aria-label={`Remove tag ${tagName(name)}`} onClick={() => commit(name, true)}>×</button>
      </span>
    })}</div></section>}
    {error && <p role="alert">{error}</p>}
    {!!data?.recent.length && <section><h3>Recent tags</h3>
      <div className="chips">{data.recent.map(name =>
        <button key={name} disabled={!targets.length}
          onClick={() => commit(name)}>{tagName(name)}</button>
      )}</div></section>}
  </>
}
