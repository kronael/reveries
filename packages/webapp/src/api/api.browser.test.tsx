import { expect, it } from 'vitest'
import { http, HttpResponse } from 'msw'
import { followUser } from './api'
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
