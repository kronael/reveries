import { useEffect, useState } from 'react'
import { request } from '../api/api'
import type { Entry } from '../api/models'
import { useAppContext } from '../AppContext'
import { formatDay } from '../utils/format'
import { toAbsoluteUrl } from '../utils/toAbsoluteUrl'
import { LinkAddress } from './LinkAddress'

const ends = [['forever', 'For ever'], ['365', '1 year'], ['30', '30 days'], ['7', '7 days']]

/** A link's tile is the shortest one that reaches its end. */
function endTile(expires?: string) {
  if (!expires) return 'forever'
  const days = (Date.parse(expires) - Date.now()) / 86_400_000
  return days <= 7 ? '7' : days <= 30 ? '30' : '365'
}

export function SharePanel() {
  const {fullEntry: entry, setShare} = useAppContext()
  const [note, setNote] = useState({text: '', failed: false})
  const [saving, setSaving] = useState(false)
  useEffect(() => setNote({text: '', failed: false}), [entry?.id])
  if (!entry) return <p role="status">Loading photo…</p>
  const {id, share} = entry
  const canLink = !!window.__homeGallery?.user
  const url = share?.url ?? (canLink ? '' : toAbsoluteUrl(`view/${id}`))
  const send = (address: string) => saving ? undefined : address
  const link = encodeURIComponent(url)
  const say = (text: string, failed = false) => setNote({text, failed})
  async function change(path: string, method: string, fields?: Record<string, string>) {
    setSaving(true)
    say('')
    try {
      const next = await request<Entry['share']>(path, {method, body: fields && new URLSearchParams(fields)})
      setShare(id, next)
      if (fields?.name) await copy(next!.url, 'The link changed. The new link is copied.', 'The link changed. Choose Copy link.')
    } catch (reason) { say((reason as Error).message, true) }
    setSaving(false)
  }
  const copy = async (text: string, done: string, refused: string) =>
    say(await navigator.clipboard?.writeText(text).then(() => done, () => refused) ?? refused)
  const linkPath = `api/links/${encodeURIComponent(share?.name ?? '')}`
  const message = note.text && <p role={note.failed ? 'alert' : 'status'}>{note.text}</p>

  if (!url) return <div className="share">
    <p>Anyone with the link can see this {entry.type === 'video' ? 'video' : 'photo'}, without an account.</p>
    <button className="primary" disabled={saving} onClick={() => void change('api/links', 'POST', {photo: id})}>Create link</button>
    {message}
  </div>
  return <div className="share">
    {share ? <>
      <LinkAddress key={share.name} url={url} name={share.name} onRename={name => void change(linkPath, 'POST', {name})} />
      <small>You can type a name into the link. The old link then stops working, and letters after the name keep strangers out.</small>
    </> : <input aria-label="Link" readOnly value={url} onFocus={event => event.target.select()} />}
    <button className="primary" disabled={saving} onClick={() => void copy(url, 'Link copied.', 'Could not copy. Select the link above and copy it.')}>Copy link</button>
    {'share' in navigator && <button disabled={saving} onClick={() => void navigator.share({url}).catch(() => {})}>Share with an app</button>}
    {message}
    {share && <>
      <fieldset className="tiles">
        <legend className="sr-only">The link works for</legend>
        {ends.map(([days, label]) => <label key={days}><input type="radio" name="days" readOnly checked={endTile(share.expires) === days}
          onClick={() => saving || void change(linkPath, 'POST', {days})} />{label}</label>)}
      </fieldset>
      <small>{share.expires ? `Works until ${formatDay(share.expires)}.` : 'Works until you stop it.'}</small>
    </>}
    <a href={send(`https://wa.me/?text=${link}`)} target="_blank" rel="noreferrer">WhatsApp</a>
    <a href={send(`https://www.facebook.com/sharer/sharer.php?u=${link}`)} target="_blank" rel="noreferrer">Facebook</a>
    <a href={send(`https://x.com/intent/post?url=${link}`)} target="_blank" rel="noreferrer">X</a>
    <a href={send(`mailto:?subject=A%20photo%20for%20you&body=${link}`)}>Email</a>
    {share ? <button className="failed" disabled={saving} onClick={() => {
      if (window.confirm('Stop sharing? The link stops working for everyone.')) void change(linkPath, 'DELETE')
    }}>Stop sharing</button> : <small>Only people who can open this gallery can open the link.</small>}
  </div>
}
