import { useRef, useState } from 'react'
import { pushEvent } from '../api/api'
import type { Entry } from '../api/models'
import { useAppContext } from '../AppContext'
import { createUuid } from '../panels/useTagWrites'
import { formatDay } from '../utils/format'

const drafts = new Map<string, string>()

export function Comments({entry}: {entry: Entry}) {
  const app = useAppContext()
  const editable = app.editable && !entry.inTrash
  const [text, setText] = useState(drafts.get(entry.id) ?? '')
  const [error, setError] = useState('')
  const [sending, setSending] = useState(false)
  const section = useRef<HTMLElement>(null)
  const comments = [...entry.comments ?? []].reverse()
  if (!editable && !comments.length) return null

  function draft(value: string) {
    drafts.set(entry.id, value)
    setText(value)
  }

  async function send(action: 'comment' | 'removeComment', value: string) {
    setError('')
    setSending(true)
    try {
      await pushEvent({type: 'userAction', id: createUuid(), targetIds: [entry.id], actions: [{action, value}]})
      if (action === 'comment') draft('')
      section.current?.focus()
    } catch (reason) { setError((reason as Error).message) }
    setSending(false)
  }

  return <section ref={section} tabIndex={-1} className="comments" aria-label="Comments">
    {editable && <form onSubmit={event => { event.preventDefault(); void send('comment', text) }}>
      <textarea aria-label="Add a comment" placeholder="Add a comment" rows={1} maxLength={2000}
        value={text} readOnly={sending} onChange={event => draft(event.target.value)} />
      {text.trim() && <button className="primary" disabled={sending}>{sending ? 'Posting…' : 'Post'}</button>}
    </form>}
    {error && <p role="alert">{error}</p>}
    {comments.map(comment => <article key={comment.id}>
      <p>{comment.text}</p>
      <small>{comment.name || 'Guest'} · {formatDay(comment.date)}</small>
      {editable && comment.own && <button disabled={sending} onClick={() => {
        if (window.confirm('Delete this comment?')) void send('removeComment', comment.id)
      }}>Delete</button>}</article>)}
  </section>
}
