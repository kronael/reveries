import { useEffect, useState } from 'react'
import { request } from './api/api'

type Plugin = {
  name: string
  version: string | null
  apiVersion: string | null
  kind: string
  url: string
  state: string
  ready: boolean
  cached?: boolean
  error?: string
  healthError?: string
  warning?: string
  capabilities: {name: string, hooks: string[], entryFields: string[]}[]
  extensions: {name: string, type: string}[]
}

export default function Plugins() {
  const [plugins, setPlugins] = useState<Plugin[]>()
  const [failed, setFailed] = useState(false)
  const [attempt, setAttempt] = useState(0)
  useEffect(() => {
    const controller = new AbortController()
    request<{data: Plugin[]}>('api/plugins.json', {signal: controller.signal})
      .then(({data}) => setPlugins(data), () => {
        if (!controller.signal.aborted) setFailed(true)
      })
    return () => controller.abort()
  }, [attempt])

  return <section aria-label="Plugin status" className="w-full overflow-y-auto p-4 sm:px-8">
    <div className="mx-auto max-w-(--content) wrap-anywhere">
      {failed ? <div className="space-y-3">
        <p role="alert">Could not load plugins.</p>
        <button type="button" onClick={() => {
          setFailed(false)
          setAttempt(attempt + 1)
        }}>Retry</button>
      </div> : !plugins ? <p role="status">Loading plugins…</p> :
        !plugins.length ? <p>No plugins registered.</p> :
        <ul className="divide-y divide-(--line)">
          {plugins.map(plugin => {
            const status = plugin.ready ? 'Ready' :
              plugin.state === 'failed' ? 'Registration failed' : 'Unavailable'
            const error = plugin.error || plugin.healthError
            const hasDetails = plugin.version || plugin.apiVersion ||
              plugin.capabilities.length > 0 || plugin.extensions.length > 0
            return <li key={JSON.stringify([plugin.name, plugin.kind, plugin.url])}
              className="space-y-1 py-4 first:pt-0">
              <div className="flex flex-wrap items-baseline gap-x-3 gap-y-1">
                <strong className="text-lg">{plugin.name}</strong>
                <p className={plugin.ready ? 'text-(--ink-2)' : 'text-(--danger)'}>
                  {status}
                </p>
              </div>
              {plugin.url && plugin.url !== plugin.name &&
                <p className="text-(--ink-2)">{plugin.url}</p>}
              {plugin.kind === 'compiled' && <p className="text-(--ink-2)">Compiled</p>}
              {plugin.cached && <p className="text-(--ink-2)">Cached descriptor</p>}
              {plugin.warning && <p className="text-(--danger)">{plugin.warning}</p>}
              {error && <p className="text-(--ink-2)">{error}</p>}
              {hasDetails && <details>
                <summary className="w-fit rounded px-2 text-(--accent)">Details</summary>
                <div className="space-y-2 border-l border-(--line) pl-3">
                  {plugin.version && <p>Version {plugin.version}</p>}
                  {plugin.apiVersion && <p>API version {plugin.apiVersion}</p>}
                  {plugin.extensions.map(extension =>
                    <p key={JSON.stringify([extension.type, extension.name])}>
                      {extension.type} extension <code>{extension.name}</code>
                    </p>)}
                  {plugin.capabilities.length > 0 && <ul className="space-y-2">
                    {plugin.capabilities.map(capability => <li key={capability.name}>
                      <p className="font-semibold">{capability.name}</p>
                      <p>Hooks {capability.hooks.join(', ')}</p>
                      {capability.entryFields.length > 0 && <>
                        <p>Fields</p>
                        <ul className="space-y-1 pl-3">
                          {capability.entryFields.map(field =>
                            <li key={field}><code>{field}</code></li>)}
                        </ul>
                      </>}
                    </li>)}
                  </ul>}
                </div>
              </details>}
            </li>
          })}
        </ul>}
    </div>
  </section>
}
