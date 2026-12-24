import { useEffect, useState } from 'react'
import { request } from '../api/api'
import { useAppContext } from '../AppContext'
import { formatDay } from '../utils/format'
import { toAbsoluteUrl } from '../utils/toAbsoluteUrl'

export function SharePanel() {
  const {fullEntry: entry, retryEntry, config} = useAppContext()
  const [message, setMessage] = useState('')
  const [saving, setSaving] = useState(false)
  useEffect(() => setMessage(''), [entry?.id, entry?.share?.url])
  if (!entry) return <p role="status">Loading photo…</p>
  const {id, share} = entry
  const canLink = !!window.__homeGallery?.user?.editable
  const url = share?.url ?? (canLink ? '' : toAbsoluteUrl(`view/${id}`))
  const link = encodeURIComponent(url)

  async function change(path: string, options: RequestInit) {
    setSaving(true)
    try {
      await request(path, options)
      retryEntry()
    } catch (reason) { setMessage((reason as Error).message) }
    setSaving(false)
  }
  async function copy() {
    try {
      await navigator.clipboard.writeText(url)
      setMessage('Link copied.')
    } catch { setMessage('Could not copy. Select the link above and copy it.') }
  }

  if (!url) return <form className="share" onSubmit={event => {
    event.preventDefault()
    const body = new URLSearchParams(new FormData(event.currentTarget) as never)
    body.set('photo', id)
    void change('api/links', {method: 'POST', body})
  }}>
    <p>Anyone with the link can see this {entry.type === 'video' ? 'video' : 'photo'}, without an account.</p>
    <label>Link name, optional<input name="name" placeholder="summer-lake" autoCapitalize="none" autoComplete="off" /></label>
    <small>Eight random characters follow the name, so nobody can guess the link.</small>
    <label>Link works for<select name="days" defaultValue="30">
      <option value="7">7 days</option><option value="30">30 days</option>
      <option value="365">1 year</option></select></label>
    <button className="primary" disabled={saving}>Create link</button>
    {message && <p role="alert">{message}</p>}
  </form>
  return <div className="share">
    <input aria-label="Link" readOnly value={url} onFocus={event => event.target.select()} />
    {'share' in navigator && <button onClick={() => void navigator.share({url}).catch(() => {})}>Share with an app</button>}
    <button onClick={() => void copy()}>Copy link</button>
    <a href={`https://wa.me/?text=${link}`} target="_blank" rel="noreferrer">WhatsApp</a>
    <a href={`https://www.facebook.com/sharer/sharer.php?u=${link}`} target="_blank" rel="noreferrer">Facebook</a>
    <a href={`https://x.com/intent/post?url=${link}`} target="_blank" rel="noreferrer">X</a>
    <a href={`mailto:?subject=A%20photo%20for%20you&body=${link}`}>Email</a>
    {message && <p role="status">{message}</p>}
    {share ? <>
      <small>Works until {formatDay(share.expires, config.format?.date)}.</small>
      <button className="failed" onClick={() => {
        if (window.confirm('Stop sharing? The link stops working for everyone.'))
          void change(`api/links/${encodeURIComponent(share.name)}`, {method: 'DELETE'})
      }}>Stop sharing</button>
    </> : <small>Only people who can open this gallery can open the link.</small>}
  </div>
}
