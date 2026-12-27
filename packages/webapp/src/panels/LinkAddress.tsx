import { useState } from 'react'

/** A name as an address can carry it: small letters without accents, digits and hyphens. */
const toSlug = (text: string) =>
  text.normalize('NFD').replace(/\p{M}/gu, '').toLowerCase().replace(/[^a-z0-9]+/g, '-').replace(/^-|-$/g, '')

/** The address of a link, shown whole. Its last part is a field that renames the link. */
export function LinkAddress({url, name, onRename}: {url: string, name: string, onRename: (name: string) => void}) {
  const [, own = name, ending = ''] = /^(.+)(-[a-z2-7]{8})$/.exec(name) ?? []
  const [draft, setDraft] = useState(own)
  function commit() {
    const next = toSlug(draft)
    setDraft(own)
    if (draft !== own && next && next !== own) onRename(next)
  }
  // Enter in the field leaves it, which saves.
  return <form className="address" onSubmit={event => { event.preventDefault(); (document.activeElement as HTMLElement).blur() }}>
    <span>{url.slice(0, -name.length).replace(/^https?:\/\//, '')}</span>
    <input aria-label="Last part of the link" value={draft} autoCapitalize="none" autoComplete="off" spellCheck={false}
      enterKeyHint="done" onChange={event => setDraft(event.target.value)} onBlur={commit}
      onFocus={event => event.target.select()} />
    <span>{ending}</span>
  </form>
}
