const documentUrl = globalThis.document?.URL

const getBaseUri = (): string => {
  if (documentUrl) {
    const base = document.querySelector('base')?.getAttribute('href') || ''
    return new URL(base, documentUrl).href
  }
  return globalThis.location?.origin || 'http://localhost:3000/'
}

export const toAbsoluteUrl = (url: string = ''): string => (
  new URL(url, getBaseUri()).href
)
