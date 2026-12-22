import { screen, within } from '@testing-library/react'
import { http, HttpResponse } from 'msw'
import { expect, it } from 'vitest'
import { userEvent } from 'vitest/browser'
import { renderGallery } from './test/gallery'
import { worker } from './test/server'

/** A long inventory scrolls far enough to reach the last plugin. */
it('scrolls to the end of the plugin inventory', async () => {
  worker.use(http.get('*/api/plugins.json', () => HttpResponse.json({
    data: Array.from({length: 100}, (_, index) => ({
      name: `plugin ${index}`, kind: 'service', state: 'registered',
      ready: true, capabilities: [], extensions: [],
    })),
  })))
  renderGallery('/plugin-status')
  const lastPlugin = await screen.findByText('plugin 99')
  const inventory = screen.getByRole('region', {name: 'Plugin status'})
  expect(inventory.contains(lastPlugin)).toBe(true)
  inventory.scrollTop = inventory.scrollHeight
  expect(inventory.scrollTop).toBeGreaterThan(0)
})

/** Settings opens the inventory with distinct service URLs and inspectable details. */
it('shows service identity, cache status, and plugin details', async () => {
  const field = 'plugin.photoMetadata.internationalPressTelecommunicationsCouncil'
  worker.use(http.get('*/api/plugins.json', () => HttpResponse.json({
    data: [
      {name: 'PhotoMetadata', kind: 'service', state: 'registered', ready: true,
        url: 'http://127.0.0.1:8001', cached: true, warning: 'Live plugin discovery failed. Using the cached descriptor.',
        version: '1.2.3', apiVersion: '1.0', extensions: [],
        capabilities: [{name: 'editorialClassification', hooks: ['database'],
          entryFields: [field]}]},
      {name: 'PhotoMetadata', kind: 'service', state: 'failed', ready: false,
        url: 'http://127.0.0.1:8002', error: 'Duplicate plugin name',
        capabilities: [], extensions: []},
      {name: 'Editorial', kind: 'compiled', state: 'registered', ready: true,
        version: '1.2.3', capabilities: [],
        extensions: [{type: 'database', name: 'editorial'}]},
    ],
  })))
  renderGallery()
  await userEvent.click(screen.getByRole('button', {name: 'Settings'}))
  const plugins = screen.getByRole('button', {name: 'Plugins'})
  expect(plugins.closest('details')).toBeNull()
  await userEvent.click(plugins)
  const serviceURL = await screen.findByText('http://127.0.0.1:8001')
  const service = within(serviceURL.closest('li')!)
  expect(service.getByText('Ready')).toBeVisible()
  expect(service.getByText('Cached descriptor')).toBeVisible()
  expect(service.getByText('Live plugin discovery failed. Using the cached descriptor.')).toBeVisible()
  expect(screen.getByText('http://127.0.0.1:8002')).toBeVisible()
  expect(screen.getByText('Registration failed')).toBeVisible()
  expect(screen.getByText('Duplicate plugin name')).toBeVisible()
  expect(service.getByText(field)).not.toBeVisible()
  await userEvent.click(service.getByText('Details'))
  expect(service.getByText(field)).toBeVisible()
  expect(service.getByText('API version 1.0')).toBeVisible()
  const compiled = within(screen.getByText('Editorial').closest('li')!)
  await userEvent.click(compiled.getByText('Details'))
  expect(compiled.getByText('Version 1.2.3')).toBeVisible()
  expect(compiled.getByText('editorial', {selector: 'code'})).toBeVisible()
})

/** A failed inventory request exposes Retry, which can load an empty result. */
it('retries a failed inventory request', async () => {
  worker.use(
    http.get('*/api/plugins.json', () =>
      HttpResponse.json({error: 'Service Unavailable'}, {status: 503}), {once: true}),
    http.get('*/api/plugins.json', () => HttpResponse.json({data: []})),
  )
  renderGallery('/plugin-status')
  expect(await screen.findByText('Could not load plugins.')).toBeVisible()
  expect(screen.queryByText(/Service Unavailable/)).toBeNull()
  await userEvent.click(screen.getByRole('button', {name: 'Retry'}))
  expect(await screen.findByText('No plugins registered.')).toBeVisible()
})
