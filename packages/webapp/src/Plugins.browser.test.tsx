import { screen } from '@testing-library/react'
import { http, HttpResponse } from 'msw'
import { expect, it } from 'vitest'
import { renderGallery } from './test/gallery'
import { worker } from './test/server'

it('scrolls to the end of the plugin inventory', async () => {
  worker.use(http.get('*/api/plugins.json', () => HttpResponse.json({
    data: Array.from({length: 100}, (_, index) => ({
      name: `plugin ${index}`, kind: 'service', state: 'registered',
      ready: true, capabilities: [],
    })),
  })))
  renderGallery('/plugin-status')
  const inventory = await screen.findByRole('region', {name: 'Plugin status'})
  expect(inventory.textContent).toContain('plugin 99')
  inventory.scrollTop = inventory.scrollHeight
  expect(inventory.scrollTop).toBeGreaterThan(0)
})
