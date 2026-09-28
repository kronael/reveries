import { TJsonSchema } from './jsonSchema.js'

export type TRemoteHealth = {
  ready: boolean
  error: string | null
}

/**
 * The gallery's side of one plugin service.
 *
 * Every call is bounded by the configured timeout: a plugin that stops
 * answering must not hold an extraction stage open.
 */
export class RemotePluginClient {
  url: string
  timeout: number

  constructor(url: string, timeout: number) {
    this.url = url.replace(/\/$/, '')
    this.timeout = timeout
  }

  async getDescriptor(): Promise<unknown> {
    return this.#getJson('/plugin.json')
  }

  async getExtractSchema(capability: string): Promise<TJsonSchema> {
    const schema = await this.#getJson(`/extract.schema.json?capability=${encodeURIComponent(capability)}`)
    return schema as TJsonSchema
  }

  async getHealth(): Promise<TRemoteHealth> {
    return this.#getJson('/ready')
      .then(() => ({ready: true, error: null}))
      .catch((err: any) => ({ready: false, error: `${err.message || err}`}))
  }

  async extract(capability: string, body: Buffer): Promise<unknown> {
    return this.#request(`/extract?capability=${encodeURIComponent(capability)}`, {
      method: 'POST',
      headers: {'Content-Type': 'image/jpeg'},
      body: body as any,
    })
  }

  async #getJson(path: string): Promise<unknown> {
    return this.#request(path, {method: 'GET'})
  }

  async #request(path: string, init: RequestInit): Promise<unknown> {
    const target = `${this.url}${path}`
    const response = await fetch(target, {
      ...init,
      signal: AbortSignal.timeout(this.timeout * 1000),
    }).catch((err: any) => {
      throw new Error(`Request to ${target} failed: ${err.message || err}`, {cause: err})
    })

    const body = await response.json().catch(() => null)
    if (!response.ok) {
      const message = (body as any)?.error?.message || `HTTP ${response.status}`
      throw new Error(`Request to ${target} failed: ${message}`)
    }
    return body
  }
}
