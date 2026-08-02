const getBaseUri = (): string => globalThis.document?.baseURI || (
  globalThis.location
    ? `${globalThis.location.protocol}//${globalThis.location.host}`
    : 'http://localhost:3000/'
)

export const toAbsoluteUrl = (url: string = ''): string => (
  new URL(url, getBaseUri()).href
)
