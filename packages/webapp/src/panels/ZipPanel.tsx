import { useState } from 'react'
import { useAppContext } from '../AppContext'
import { countLabel, plural } from '../utils/format'

/** Reads aloud and types easily, like "tokavi-47": no l, y, z, 0 or 1, which people mix up. */
function newPassword() {
  const pick = (from: string) => from[crypto.getRandomValues(new Uint32Array(1))[0] % from.length]
  const syllable = () => pick('bdfghjkmnprstv') + pick('aeiou')
  return syllable() + syllable() + syllable() + pick('-+!?') + pick('23456789') + pick('23456789')
}

export function ZipPanel() {
  const {route, page, selectMode, selected} = useAppContext()
  const [password] = useState(newPassword)
  const [message, setMessage] = useState('')
  async function copy() {
    try {
      await navigator.clipboard.writeText(password)
      setMessage('Password copied.')
    } catch { setMessage('Could not copy. Select the password above and copy it.') }
  }
  return <form className="share" method="post" action="api/zip">
    <p>{selectMode ? plural(selected.size, 'photo') : countLabel(page)} in one ZIP file. This password opens it:</p>
    <input className="password" name="password" aria-label="Password" readOnly value={password}
      onFocus={event => event.target.select()} />
    <button type="button" onClick={() => void copy()}>Copy password</button>
    {selectMode ? [...selected].map(id => <input key={id} type="hidden" name="id" value={id} />)
      : <input type="hidden" name="q" value={route.query} />}
    <button className="primary" disabled={selectMode && !selected.size}>Download</button>
    {message && <p role="status">{message}</p>}
    <small>Keep the password. The gallery does not store it. If you lose it, download the photos again.
      If Windows cannot open the file, use the free program 7-Zip.</small>
  </form>
}
