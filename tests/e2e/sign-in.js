import { expect } from '@playwright/test'

export async function signIn(context, baseURL, user) {
  const response = await context.request.post(new URL('auth/sign-in', baseURL).href, {
    form: user,
    maxRedirects: 0,
  })
  expect(response.status()).toBe(303)
}
