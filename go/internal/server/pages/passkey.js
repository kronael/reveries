const toBytes = text => Uint8Array.from(atob(text.replaceAll('-', '+').replaceAll('_', '/')), char => char.charCodeAt(0))
const toText = buffer => btoa(String.fromCharCode(...new Uint8Array(buffer)))
  .replaceAll('+', '-').replaceAll('/', '_').replaceAll('=', '')

async function send(url, body) {
  const response = await fetch(url, {method: 'POST', body})
  if (!response.ok) throw new Error((await response.json()).error.message)
  return response
}

async function usePasskey(form) {
  const {publicKey} = await (await send(form.action, new URLSearchParams(new FormData(form)))).json()
  publicKey.challenge = toBytes(publicKey.challenge)
  for (const known of publicKey.excludeCredentials ?? []) known.id = toBytes(known.id)
  if (publicKey.user) publicKey.user.id = toBytes(publicKey.user.id)
  const made = await navigator.credentials[publicKey.user ? 'create' : 'get']({publicKey})
  const response = {}
  for (const part of ['clientDataJSON', 'attestationObject', 'authenticatorData', 'signature', 'userHandle'])
    if (made.response[part]) response[part] = toText(made.response[part])
  await send(`${form.action}/finish`, JSON.stringify({id: made.id, rawId: made.id, type: made.type, response}))
  location.assign(form.dataset.next)
}

// A passkey works only on the host that made it, so the form stays hidden elsewhere.
for (const form of document.querySelectorAll('form[data-host]')) {
  if (!window.PublicKeyCredential || location.hostname !== form.dataset.host) continue
  form.hidden = false
  form.nextElementSibling?.matches('p') && form.nextElementSibling.remove()
  form.addEventListener('submit', event => {
    event.preventDefault()
    const message = form.querySelector('[role="alert"]')
    message.textContent = ''
    usePasskey(form).catch(reason => {
      message.textContent = {
        NotAllowedError: 'No passkey was used. Try again.',
        InvalidStateError: 'This device already has your passkey.',
        TypeError: 'No connection to the gallery. Try again.',
        Error: reason.message,
      }[reason.name] ?? 'The passkey does not work here. Sign in another way.'
    })
  })
}
