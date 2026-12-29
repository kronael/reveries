/** Map routes reject malformed coordinates and keep zero-valued positions visible. */
import { screen, waitFor } from '@testing-library/react'
import { http, HttpResponse } from 'msw'
import { describe, expect, it } from 'vitest'
import { page, userEvent } from 'vitest/browser'
import { renderGallery } from '../test/gallery'
import { item, searchPage } from '../test/fixtures'
import { worker } from '../test/server'
import { initialView } from './queryParams'

describe('standalone map', () => {
  it('RV166: uses finite defaults for malformed map parameters', () => {
    expect(initialView('?lat=nope&lng=Infinity&zoom=-2')).toEqual({lat: 0, lng: 0, zoom: 2})
    expect(initialView('?lat=0&lng=0&zoom=14')).toEqual({lat: 0, lng: 0, zoom: 14})
  })

  it('RV166: a malformed map URL still renders the map controls', async () => {
    worker.use(http.get('*/api/search.json', () => HttpResponse.json(searchPage([]))))
    renderGallery('/map?lat=abc&lng=16.6')
    expect(await screen.findByRole('button', {name: 'Zoom in'})).toBeTruthy()
    expect(await screen.findByText('No photos in this part of the map.')).toBeTruthy()
    expect(screen.queryByRole('alert')).toBeNull()
  })

  it('requests at most 1000 bound photos and shows the subset warning', async () => {
    const requests: URL[] = []
    worker.use(http.get('*/api/search.json', ({request}) => {
      const url = new URL(request.url)
      requests.push(url)
      return HttpResponse.json(searchPage([item({lat: 0, lng: 0})], 0, 2000))
    }))
    renderGallery('/map?lat=0&lng=0&zoom=14&q=tag%3Asummer')
    expect(await screen.findByText('Showing 1 of 2000 photos. Zoom in to see more.')).toBeTruthy()
    await waitFor(() => expect(requests.some(url => url.searchParams.get('limit') === '1000')).toBe(true))
    const q = requests.find(url => url.searchParams.get('limit') === '1000')!.searchParams.get('q')!
    expect(q).toMatch(/^latitude in \[.+\] longitude in \[.+\] tag:summer$/)
    expect(screen.getByRole('button', {name: /^Photo from /})).toBeTruthy()
  })

  it('groups photos of one place and opens their dates', async () => {
    worker.use(http.get('*/api/search.json', () => HttpResponse.json(searchPage(Array.from({length: 5}, (_, index) =>
      item({id: `photo-${index}`, date: `2024-06-0${index + 1}T12:00:00.000Z`, lat: 0, lng: 0}))))))
    renderGallery('/map?lat=0&lng=0&zoom=14')
    await userEvent.click(await screen.findByText('5'))
    expect(await screen.findAllByRole('img', {name: /^Photo from .* June 2024/})).toHaveLength(5)
    await userEvent.click(screen.getByRole('button', {name: 'Show all from 1 June 2024 to 5 June 2024'}))
    await waitFor(() => expect(screen.getByLabelText('Current URL').textContent).toContain('/photos?q=date+in'))
  })

  it('shows only the failure when a refresh fails, and recovers on Retry', async () => {
    let failing = true
    worker.use(http.get('*/api/search.json', () => failing
      ? new HttpResponse('down', {status: 500}) : HttpResponse.json(searchPage([]))))
    renderGallery('/map')
    await screen.findByRole('alert')
    expect(screen.queryByText('No photos in this part of the map.')).toBeNull()
    failing = false
    await userEvent.click(screen.getByRole('button', {name: 'Retry'}))
    expect(await screen.findByText('No photos in this part of the map.')).toBeTruthy()
    expect(screen.queryByRole('alert')).toBeNull()
  })

  it('goes back to the photo it was opened from after the map has moved', async () => {
    window.__homeGallery = {searchQuery: '', searchPage: searchPage([item({id: 'one', lat: 50, lng: 14})])}
    renderGallery('/view/one')
    await screen.findByRole('button', {name: 'Shortcuts'})
    await userEvent.keyboard('m')
    await waitFor(() => expect(document.querySelector('.leaflet-container')).not.toBeNull())
    const address = () => screen.getByLabelText('Current URL').textContent
    const opened = address()
    await userEvent.click(document.querySelector('.leaflet-control-zoom-in')!)
    await waitFor(() => expect(address()).not.toBe(opened))
    await userEvent.keyboard('{Escape}')
    await waitFor(() => expect(address()).toBe('/view/one'))
  })

  it('keeps the map credit readable and below the status', async () => {
    await page.viewport(390, 844)
    worker.use(http.get('*/api/search.json', () => HttpResponse.json(searchPage([]))))
    renderGallery('/map')
    await screen.findByText('No photos in this part of the map.')
    const credit = document.querySelector('.leaflet-control-attribution')!
    expect(getComputedStyle(credit).backgroundColor).toBe('rgb(33, 33, 30)')
    expect(getComputedStyle(credit).color).toBe('rgb(190, 187, 178)')
    expect(credit.querySelector('a')!.getBoundingClientRect().height).toBeGreaterThanOrEqual(44)
    expect(document.querySelector('.map-message')!.getBoundingClientRect().bottom)
      .toBeLessThanOrEqual(credit.getBoundingClientRect().top)
    await page.viewport(1000, 700)
  })
})
