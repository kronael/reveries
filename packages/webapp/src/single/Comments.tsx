import { useState } from 'react'
import { pushEvent } from '../api/api'
import { useAppContext } from '../AppContext'
import { createUuid } from '../panels/useTagWrites'
import { formatDayTime } from '../utils/format'

export function Comments() {
  const {fullEntry: entry, editable, route, config} = useAppContext()
  const [text, setText] = useState('')
  const [error, setError] = useState('')
  const [saving, setSaving] = useState(false)
  const comments = entry?.comments ?? []
  if (!entry || route.shared || !editable && !comments.length) return null
  const id = entry.id

  async function send(action: 'comment' | 'removeComment', value: string) {
    setError('')
    if (action === 'comment') setSaving(true)
    try {
      await pushEvent({type: 'userAction', id: createUuid(), targetIds: [id],
        actions: [{action, value}]})
      if (action === 'comment') setText('')
    } catch (reason) {
      setError((reason as Error).message)
    }
    if (action === 'comment') setSaving(false)
  }

  return <section>
    <h3>Comments</h3>
    {comments.map(comment => <p key={comment.id}>
      {comment.user} {formatDayTime(comment.date, config.format)}: {comment.text}
      {editable && comment.own && <button aria-label="Remove comment"
        onClick={() => void send('removeComment', comment.id)}>×</button>}</p>)}
    {editable && <form onSubmit={event => { event.preventDefault(); void send('comment', text) }}>
      <input aria-label="Add comment" placeholder="Add comment" value={text} readOnly={saving}
        onChange={event => setText(event.target.value)} />
      <button className="primary" type="submit" disabled={!text.trim() || saving}>{saving ? 'Saving…' : 'Save'}</button>
    </form>}
    {editable && <small>Anyone who can see this photo in the gallery can read comments, signed in or not. Share links and photo links show none.</small>}
    {error && <p role="alert">{error}</p>}
  </section>
}
