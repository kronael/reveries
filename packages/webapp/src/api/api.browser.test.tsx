import { expect, it } from 'vitest'
import { http, HttpResponse } from 'msw'
import { followUser, suggestions } from './api'
import { worker } from '../test/server'

/** A follow accepts an empty 204 response and sends the form fields. */
it('accepts an empty follow response', async () => {
  const bodies: string[] = []
  worker.use(http.post('*/auth/follow', async ({request}) => {
    bodies.push(await request.text())
    return new HttpResponse(null, {status: 204})
  }))
  await expect(followUser('alice', true)).resolves.toBeUndefined()
  await expect(followUser('alice', false)).resolves.toBeUndefined()
  expect(bodies).toEqual(['user=alice&show=1', 'user=alice&show='])
})

/** A refused follow exposes the API message and dispatches the auth event. */
it('uses shared error handling for a refused follow', async () => {
  let events = 0
  const onAuthError = () => { events++ }
  window.addEventListener('gallery-auth-error', onAuthError)
  worker.use(http.post('*/auth/follow', () => HttpResponse.json({
    error: {message: 'Sign in to follow a user'},
  }, {status: 401})))
  try {
    await expect(followUser('alice', true)).rejects.toMatchObject({
      message: 'Sign in to follow a user', status: 401,
    })
    expect(events).toBe(1)
  } finally {
    window.removeEventListener('gallery-auth-error', onAuthError)
  }
})

/** A lost connection and an answer without a message are told in words, never as the browser or a status code says it. */
it('says in plain words that no answer came', async () => {
  worker.use(http.get('*/api/suggest.json', () => HttpResponse.error()))
  await expect(suggestions()).rejects.toThrow('No connection to the gallery. Try again.')
  worker.use(http.get('*/api/suggest.json', () => new HttpResponse('<h1>502 Bad Gateway</h1>', {status: 502})))
  await expect(suggestions()).rejects.toThrow('The gallery does not work right now. Try again in a minute.')
})
