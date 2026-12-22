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

  if (error) return <p role="alert">Could not load plugins. {error}</p>
  if (!plugins) return <p role="status">Loading plugins…</p>
  if (!plugins.length) return <p>No plugins registered.</p>
  return <section aria-label="Plugin status" className="w-full overflow-y-auto">
    <ul>{plugins.map(plugin => <li key={JSON.stringify([plugin.name, plugin.kind, plugin.url])}>
      <strong>{plugin.name}</strong> · {plugin.kind} · {plugin.ready ? 'Ready' :
        plugin.state === 'failed' ? 'Registration failed' : 'Unavailable'}
      {plugin.healthError && <p>{plugin.healthError}</p>}
      <ul>{plugin.capabilities.map(capability => <li key={capability.name}>
        {capability.name}{capability.entryFields.length > 0 && <> · {capability.entryFields.join(', ')}</>}
      </li>)}</ul>
    </li>)}</ul>
  </section>
}
