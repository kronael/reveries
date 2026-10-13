import { useState } from 'react'
import { useAppContext } from '../AppContext'
import { v4 as uuid } from 'uuid'
import { toAbsoluteUrl } from '../utils/toAbsoluteUrl'
import { useSuggestions } from './useSuggestions'

export function TagPanel() {
  const {page, selected, setSelected, route, fullEntry, editable, submit, tagWrites: chips, sendTag} = useAppContext()
  const {data, error} = useSuggestions('', 1000)
  const [text, setText] = useState('')
  const targets = route.viewer ? fullEntry ? [fullEntry] : [] : page.items.filter(item => selected.has(item.id))
  const names = new Set(targets.flatMap(item => item.tags || []))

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
    {editable && <section>
      <p>{targets.length ? `${targets.length} selected` : 'Select photos to tag'}</p>
      {!route.viewer && <div className="chips">
        <button onClick={() => setSelected(new Set(page.items.map(item => item.id)))}>Select all loaded</button>
        <button onClick={() => setSelected(new Set())}>Clear selection</button>
      </div>}
      <div className="chips">{[...names].map(name => {
        const count = targets.filter(item => item.tags?.includes(name)).length
        return <span key={name}>{name} {count < targets.length && `${count}/${targets.length}`}
          <button aria-label={`Remove tag ${name}`} onClick={() => commit(name, true)}>×</button>
        </span>
      })}</div>
      <form onSubmit={event => { event.preventDefault(); commitText(text) }}>
        <input aria-label="Add tag" placeholder="Add tag" value={text} disabled={!targets.length}
          list="tag-suggestions" onChange={event => {
            const value = event.target.value
            if (value.includes(',')) commitText(value)
            else setText(value)
          }} />
        <datalist id="tag-suggestions">{data?.tags.map(row => <option key={row.name} value={row.name} />)}</datalist>
      </form>
      <div className="chips">{chips.map(chip => <button key={chip.event.id}
        disabled={chip.sending} className={chip.error ? 'failed' : ''}
        onClick={() => void sendTag(chip.event)}>
        {chip.error ? 'Retry' : 'Sending'} {chip.event.actions[0].value}
      </button>)}</div>
      {chips.filter(chip => chip.error).map(chip => <p key={chip.event.id} role="alert">{chip.error}</p>)}
      <h3>Recent</h3><div className="chips">{data?.recent.map(name =>
        <button key={name} disabled={!targets.length} onClick={() => commit(name)}>{name}</button>)}</div>
    </section>}
    <section><h3>All tags</h3>
      {error && <p role="alert">{error}</p>}
      {!data && !error && <p role="status">Loading tags…</p>}
      {data && !data.tags.length && !data.directories.length && <p>No tags yet. Select photos and type a tag.</p>}
      <div className="tag-cards">{[...(data?.tags || []), ...(data?.directories || [])].map(row =>
        <button key={row.query} aria-label={row.path || row.name} onClick={() => submit(row.query, true)}>
          {row.cover && <img src={toAbsoluteUrl(`files/${row.cover}`)} alt="" />}
          <span>{row.path ? `▱ ${row.path.split('/').pop()}` : row.name}</span> <small>{row.count}</small>
        </button>)}</div>
    </section>
  </>
}
