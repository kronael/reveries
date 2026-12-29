/** Phones navigate by a bottom tab bar and open menus as bottom sheets; desktop keeps its bar. */
import { fireEvent, screen, waitFor, within } from '@testing-library/react'
import { afterEach, describe, expect, it } from 'vitest'
import { page, userEvent } from 'vitest/browser'
import { findTile, menuAction, renderGallery } from '../test/gallery'
import { item, searchPage } from '../test/fixtures'

afterEach(async () => { await page.viewport(1000, 700) })

function seed(count = 2) {
  window.__homeGallery = {searchQuery: '', searchPage:
    searchPage(Array.from({length: count}, (_, index) => item({id: `photo-${index}`})))}
}

const tabs = () => screen.queryByRole('navigation', {name: 'Main'})
const button = (name: string) => screen.getByRole('button', {name})
const box = (selector: string) => document.querySelector(selector)!.getBoundingClientRect()
const url = () => screen.getByLabelText('Current URL').textContent

async function phone(path: string) {
  await page.viewport(390, 844)
  return renderGallery(path)
}

function expectSheet() {
  const sheet = box('.menu-actions')
  expect([sheet.left, sheet.right, sheet.bottom]).toEqual([0, 390, 844])
  const rows = document.querySelectorAll('.menu-actions :is(button, a, label, summary)')
  expect(rows.length).toBeGreaterThan(0)
  for (const row of rows) {
    expect(row.getBoundingClientRect().height).toBeGreaterThanOrEqual(52)
    expect(row.getBoundingClientRect().width).toBe(390)
  }
}

describe('phone tab bar', () => {
  it.each([['/', 'Home'], ['/photos?q=', 'Photos'], ['/search/tag%3Asummer', 'Search'],
    ['/browse/albums', 'Home'], ['/plugin-status', '']])(
    'sits at the bottom edge of %s with one current target', async (path, current) => {
      seed()
      await phone(path)
      const bar = within(tabs()!)
      const targets = bar.getAllByRole('button')
      expect(targets.map(target => target.textContent)).toEqual(['Home', 'Photos', 'Search', 'Settings'])
      expect(targets.filter(target => target.getAttribute('aria-current') === 'page')
        .map(target => target.textContent).join()).toBe(current)
      expect(targets.map(target => target.getBoundingClientRect().width)).toEqual([97.5, 97.5, 97.5, 97.5])
      for (const target of targets) expect(target.getBoundingClientRect().height).toBeGreaterThanOrEqual(48)
      expect(box('.tab-bar').bottom).toBe(844)
      for (const name of ['Home', 'Search', 'Settings'])
        expect(screen.getAllByRole('button', {name}).filter(node => node.getAttribute('type') !== 'submit')).toHaveLength(1)
    })

  it.each(['/view/photo-0', '/play'])('is absent on %s', async path => {
    seed()
    await phone(path)
    await screen.findByRole('img', {name: /^(Trips\/Summer image.jpg|Photo .*)$/})
    expect(tabs()).toBeNull()
  })

  it('is absent in selection mode', async () => {
    seed()
    await phone('/photos?q=')
    await findTile('photo-0')
    await menuAction('Select photos')
    expect(tabs()).toBeNull()
  })

  it('moves between Home, Photos and Search', async () => {
    seed()
    await phone('/photos?q=')
    await userEvent.click(button('Search'))
    await waitFor(() => expect(url()).toBe('/'))
    expect(document.activeElement).toBe(screen.getByRole('textbox', {name: 'Search photos, tags, places'}))
    await userEvent.click(button('Home'))
    expect(screen.queryByText('Describe a photo, or choose a tag, folder or date.')).toBeNull()
    await userEvent.click(button('Photos'))
    await waitFor(() => expect(url()).toBe('/photos?q='))
  })

  it('never covers the last photo, a panel or the status strip', async () => {
    seed(60)
    window.__homeGallery!.searchQuery = 'tag:summer'
    window.__homeGallery!.searchPage!.title = 'Tag summer'
    await phone('/photos?q=tag%3Asummer')
    await findTile('photo-0')
    const top = box('.tab-bar').top
    const scroll = screen.getByLabelText('Photo stream')
    scroll.scrollTop = scroll.scrollHeight
    fireEvent.scroll(scroll)
    const last = await findTile('photo-59')
    await waitFor(() => expect(last.getBoundingClientRect().bottom).toBeLessThanOrEqual(top))
    await userEvent.click(button('Settings'))
    await userEvent.click(button('Shortcuts'))
    await waitFor(() => expect(box('.panel').bottom).toBeLessThanOrEqual(top))
  })

  it('drops the All photos category and the site footer', async () => {
    seed()
    window.__homeGallery!.user = {username: 'alice', name: 'Alice'}
    await phone('/')
    await screen.findByRole('button', {name: 'Albums'})
    expect(screen.queryByRole('button', {name: 'All photos'})).toBeNull()
    expect(screen.queryByRole('contentinfo')).toBeNull()
  })
})

describe('phone sheets', () => {
  it.each([['/', 'Settings'], ['/photos?q=', 'Settings'], ['/photos?q=', 'Actions']])(
    'opens on %s from %s and returns focus on Escape and on an outside tap', async (path, name) => {
      seed()
      await phone(path)
      await findTile('photo-0').catch(() => {})
      const opener = button(name)
      for (const close of [
        () => userEvent.keyboard('{Escape}'),
        () => userEvent.click(document.querySelector('.menu-backdrop')!, {position: {x: 10, y: 10}}),
      ]) {
        await userEvent.click(opener)
        if (name === 'Settings') await userEvent.click(screen.getByText('Advanced'))
        await waitFor(expectSheet)
        expect(document.querySelectorAll('.menu-actions')).toHaveLength(1)
        await close()
        expect(document.querySelector('.menu-actions')).toBeNull()
        expect(document.activeElement).toBe(opener)
      }
      expect(url()).toBe(path)
    })

  it('covers the tab bar and the top bar with the dimmed page', async () => {
    seed()
    await phone('/photos?q=')
    await findTile('photo-0')
    for (const name of ['Actions', 'Settings']) {
      await userEvent.click(button(name))
      for (const [x, y] of [[50, 20], [340, 20]])
        expect(document.elementFromPoint(x, y)?.className).toBe('menu-backdrop')
      await userEvent.keyboard('{Escape}')
    }
  })
})

describe('desktop', () => {
  it('keeps the top bar and its dropdown with no tab bar', async () => {
    await page.viewport(1440, 900)
    seed()
    window.__homeGallery!.user = {username: 'alice', name: 'Alice'}
    renderGallery('/')
    await screen.findByRole('button', {name: 'All photos'})
    expect(tabs()).toBeNull()
    expect(await screen.findByRole('contentinfo')).toBeTruthy()
    for (const name of ['Search', 'Settings']) expect(screen.getAllByRole('button', {name})).toHaveLength(1)
    await userEvent.click(button('Settings'))
    expect(box('.menu-actions').width).toBeLessThan(400)
    expect(box('.menu-actions').top).toBeLessThan(80)
    expect(within(screen.getByRole('group', {name: 'Settings'}))
      .getByRole('link', {name: 'About'}).getAttribute('href')).toMatch(/\/about$/)
  })

  it('shows one Home button on a list', async () => {
    await page.viewport(1440, 900)
    seed()
    renderGallery('/photos?q=')
    await findTile('photo-0')
    expect(tabs()).toBeNull()
    expect(screen.getAllByRole('button', {name: 'Home'})).toHaveLength(1)
    expect(screen.queryByRole('button', {name: 'Settings'})).toBeNull()
  })
})

/** One order everywhere: Back, then Home, at the left of every page but Home and the categories. */
it.each(['/photos', '/photos?q=tag%3Asun', '/view/photo-0', '/map', '/similar/photo-0', '/plugin-status',
  '/after?q=story%3Aone'])('begins the bar of %s with Back and Home', async path => {
  window.__homeGallery = {searchQuery: '', searchPage: searchPage([item({id: 'photo-0'})])}
  renderGallery(path)
  await waitFor(() => expect([...document.querySelectorAll('.gallery-bar > button')].slice(0, 2)
    .map(button => button.getAttribute('aria-label'))).toEqual(['Back', 'Home']))
})

it.each(['/', '/search/sun', '/browse/people', '/browse/albums'])('offers no Back on %s', async path => {
  window.__homeGallery = {searchQuery: '', searchPage: searchPage([item({id: 'photo-0'})])}
  renderGallery(path)
  await waitFor(() => expect(document.querySelector('.gallery-bar button')).not.toBeNull())
  expect(document.querySelector('.gallery-bar [aria-label="Back"]')).toBeNull()
})

it('holds a long name to two lines of a phone bar', async () => {
  seed()
  window.__homeGallery!.searchQuery = 'tag:"person/Anna"'
  const name = 'Anna Maria Theresia Josepha Walburga Amalia of Habsburg and Lorraine the Younger'
  Object.assign(window.__homeGallery!.searchPage!, {title: name, name, nameable: true})
  await page.viewport(360, 700)
  renderGallery(`/photos?${new URLSearchParams({q: 'tag:"person/Anna"'})}`)
  await findTile('photo-0')
  const title = document.querySelector<HTMLElement>('.page-title .title-text')!
  expect(title.textContent).toBe(name)
  expect(title.clientHeight).toBeLessThanOrEqual(2 * parseFloat(getComputedStyle(title).lineHeight) + 1)
})
