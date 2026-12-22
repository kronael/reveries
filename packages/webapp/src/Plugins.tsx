import { useEffect, useState } from 'react'
import { request } from './api/api'

type Plugin = {
  name: string
  kind: string
  url: string
  state: string
  ready: boolean
  healthError?: string
  capabilities: {name: string, entryFields: string[]}[]
}

export default function Plugins() {
  const [plugins, setPlugins] = useState<Plugin[]>()
  const [error, setError] = useState('')
  useEffect(() => {
    const controller = new AbortController()
    request<{data: Plugin[]}>('api/plugins.json', {signal: controller.signal})
      .then(({data}) => setPlugins(data), err => {
        if (!controller.signal.aborted) setError(err.message)
      })
    return () => controller.abort()
  }, [])

  return <section className="plugin-status" aria-label="Plugin status">
    {error && <p role="alert">Could not load plugins. {error}</p>}
    {!error && !plugins && <p role="status">Loading plugins…</p>}
    {plugins?.length === 0 && <p>No plugins registered.</p>}
    {!!plugins?.length && <ul>
      {plugins.map(plugin => <li key={JSON.stringify([plugin.name, plugin.kind, plugin.url])}>
        <div className="plugin-heading">
          <h2>{plugin.name}</h2>
          <span>{plugin.kind} · {plugin.ready ? 'Ready' :
            plugin.state === 'failed' ? 'Registration failed' : 'Unavailable'}</span>
        </div>
        {plugin.healthError && <p>{plugin.healthError}</p>}
        <ul>{plugin.capabilities.map(capability => <li key={capability.name}>
          {capability.name}{capability.entryFields.length > 0 && <> · {capability.entryFields.join(', ')}</>}
        </li>)}</ul>
      </li>)}
    </ul>}
  </section>
}
