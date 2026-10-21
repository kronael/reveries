import { useState } from 'react'
import { useAppContext } from '../AppContext'
import { getHigherPreviewUrl } from '../utils/preview'
import { plural } from '../utils/format'
import { useSuggestions } from './useSuggestions'

function uuid() {
  const bytes = crypto.getRandomValues(new Uint8Array(16))
  bytes[6] = bytes[6] & 15 | 64
  bytes[8] = bytes[8] & 63 | 128
  const hex = Array.from(bytes, byte => byte.toString(16).padStart(2, '0')).join('')
  return `${hex.slice(0, 8)}-${hex.slice(8, 12)}-${hex.slice(12, 16)}-${hex.slice(16, 20)}-${hex.slice(20)}`
}

export function TagPanel() {
  const {page, selected, route, fullEntry, tagWrites: chips, sendTag, saved, phone} = useAppContext()
  const {data, error} = useSuggestions('', 1000)
  const [text, setText] = useState('')
  const targets = route.viewer ? fullEntry ? [fullEntry] : [] : page.items.filter(item => selected.has(item.id))
  const names = new Set(targets.flatMap(item => item.tags || []))
  const savedHere = saved && saved.targetIds.every(id =>
    targets.some(item => item.id === id))

  function commit(value: string, remove = false) {
    const name = value.trim()
    const targetIds = targets.filter(item => !remove || item.tags?.includes(name)).map(item => item.id)
    if (!name || !targetIds.length) return
    void sendTag({type: 'userAction', id: uuid(), targetIds,
      actions: [{action: remove ? 'removeTag' : 'addTag', value: name}]})
  }

  function commitText(value: string) {
    [...new Set(value.split(',').map(name => name.trim()).filter(Boolean))].forEach(name => commit(name))
    setText('')
  }

  return <>
    <p>{route.viewer ? 'This photo' : `${plural(targets.length, 'photo')} selected`}</p>
    <div className="tag-targets" aria-label="Tag targets">{targets.slice(0, 8).map(item =>
      <img key={item.id} src={getHigherPreviewUrl(item.previews, 80) || undefined} alt={item.date} />)}</div>
    <form className="tag-input" onSubmit={event => { event.preventDefault(); commitText(text) }}>
      <input aria-label="Add tag" placeholder="Add tag" autoFocus={!phone} value={text} disabled={!targets.length}
        list="tag-suggestions" onChange={event => {
          const value = event.target.value
          if (value.includes(',')) commitText(value)
          else setText(value)
        }} />
      <button className="primary" type="submit" disabled={!targets.length || !text.trim()}>Add</button>
      <datalist id="tag-suggestions">{data?.tags.map(row => <option key={row.name} value={row.name} />)}</datalist>
    </form>
    {savedHere && <p role="status">{saved.actions[0].value} {saved.actions[0].action === 'addTag'
      ? 'added to' : 'removed from'} {plural(saved.targetIds.length, 'photo')}.</p>}
    <div className="chips">{chips.map(chip => <div key={chip.event.id}>
      <button disabled={chip.sending} className={chip.error ? 'failed' : ''}
        onClick={() => void sendTag(chip.event)}>
        {chip.error ? 'Retry' : 'Sending'} {chip.event.actions[0].value}
      </button><small> {plural(chip.event.targetIds.length, 'photo')}</small>
      {chip.error && <p role="alert">{chip.error}</p>}
    </div>)}</div>
    {!names.size && !!targets.length &&
      <p>No tags on {targets.length === 1 ? 'this photo' : 'these photos'} yet.</p>}
    {!!names.size && <section><h3>Current tags</h3><div className="chips">{[...names].map(name => {
      const count = targets.filter(item => item.tags?.includes(name)).length
      return <span key={name}>{name} {count < targets.length && `${count}/${targets.length}`}
        <button aria-label={`Remove tag ${name}`} onClick={() => commit(name, true)}>×</button>
      </span>
    })}</div></section>}
    {error && <p role="alert">{error}</p>}
    {!!data?.recent.length && <section><h3>Recent tags</h3><div className="chips">{data.recent.map(name =>
      <button key={name} disabled={!targets.length} onClick={() => commit(name)}>{name}</button>)}</div></section>}
  </>
}
