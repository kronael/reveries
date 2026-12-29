/** Responsive tools preserve photo space, focus, query context, and visible position. */
import { act, fireEvent, screen, waitFor, within } from '@testing-library/react'
import { afterEach, describe, expect, it, vi } from 'vitest'
import { page, userEvent } from 'vitest/browser'
import { delay, http, HttpResponse } from 'msw'
import { check, findTile, renderGallery, menuAction, tile, tiles } from './test/gallery'
import { imageEntry, item, searchPage } from './test/fixtures'
import { worker } from './test/server'

afterEach(async () => { await page.viewport(1000, 700) })

function seed(count = 2) {
  window.__homeGallery = {searchQuery: '', searchPage:
    searchPage(Array.from({length: count}, (_, index) => item({id: `photo-${index}`})))}
}

describe('responsive screens', () => {
  it('opens a photo from a tap on its corner until selection starts', async () => {
    seed()
    renderGallery('/photos?q=')
    const open = await findTile('photo-1')
    const box = open.getBoundingClientRect()
    const corner = () => document.elementFromPoint(box.left + 22, box.top + 22)?.closest('button')
    expect(corner()).toBe(open)
    await menuAction('Select photos')
    expect(corner()?.getAttribute('aria-label')).toMatch(/^Select photo from .*2024/)
  })

  it('keeps the phone title, count and Actions menu on screen at 390 px', async () => {
    await page.viewport(390, 844)
    seed()
    window.__homeGallery!.searchQuery = 'tag:summer'
    window.__homeGallery!.searchPage!.title = 'Tag summer'
    renderGallery('/photos?q=tag%3Asummer')
    await findTile('photo-0')
    const title = document.querySelector<HTMLElement>('.page-title')!
    expect(title.textContent).toBe('Tag summer · 2 photos')
    expect(title.getBoundingClientRect().width).toBeGreaterThanOrEqual(120)
    const actions = screen.getByRole('button', {name: 'Actions'})
    const box = actions.getBoundingClientRect()
    expect(title.getBoundingClientRect().top).toBeLessThan(box.bottom)
    expect(title.getBoundingClientRect().bottom).toBeGreaterThan(box.top)
    expect(box.right).toBeLessThanOrEqual(390)
    const sort = screen.getByRole('combobox', {name: 'Sort by'}).getBoundingClientRect()
    expect(sort.top).toBe(box.top)
    expect(sort.right).toBeLessThanOrEqual(box.left)
    expect([sort.width, sort.height]).toEqual([48, 48])
    expect(document.querySelector('.stream')!.getBoundingClientRect().top).toBe(56)
    await userEvent.click(actions)
    const menu = document.querySelector('.menu-actions')!.getBoundingClientRect()
    expect(menu.left).toBeGreaterThanOrEqual(0)
    expect(menu.right).toBeLessThanOrEqual(390)
  })

  /** A long phone title wraps instead of clipping the count that shares its line. */
  it('shows the whole long title and its count at 390 px', async () => {
    await page.viewport(390, 844)
    seed()
    window.__homeGallery!.searchQuery = 'tag:summer'
    window.__homeGallery!.searchPage!.title = 'Tag summer holidays at the northern lakes'
    renderGallery('/photos?q=tag%3Asummer')
    await findTile('photo-0')
    const title = document.querySelector<HTMLElement>('.page-title')!
    expect(title.textContent).toBe('Tag summer holidays at the northern lakes · 2 photos')
    expect(title.scrollWidth).toBeLessThanOrEqual(title.clientWidth)
    expect(screen.getByRole('button', {name: 'Actions'}).getBoundingClientRect().right).toBeLessThanOrEqual(390)
  })

  /** The phone toolbox clears the sheet and retains accessible names without labels. */
  it('shows the viewer tools in an open toolbox and icons only without Names under buttons', async () => {
    await page.viewport(390, 844)
    seed()
    const viewer = renderGallery('/view/photo-0')
    await screen.findByRole('img', {name: 'Trips/Summer image.jpg'})
    const toolbar = screen.getByRole('toolbar', {name: 'Tools'})
    expect(getComputedStyle(document.querySelector('.viewer-bar')!).backgroundImage).toBe('none')
    expect(screen.queryByRole('button', {name: 'Actions'})).toBeNull()
    const buttons = within(toolbar).getAllByRole('button')
    expect(buttons.map(button => button.textContent)).toEqual(['Share', 'Comment', 'Edit tags', 'Similar'])
    for (const button of buttons) {
      const box = button.getBoundingClientRect()
      expect(box.width).toBeGreaterThanOrEqual(48)
      expect(box.height).toBeGreaterThanOrEqual(48)
      expect(box.left).toBeGreaterThanOrEqual(0)
      expect(box.right).toBeLessThanOrEqual(390)
      expect(box.top).toBeGreaterThan(422)
    }
    expect(toolbar.getBoundingClientRect().bottom).toBeLessThanOrEqual(844)
    await userEvent.click(within(toolbar).getByRole('button', {name: /^Details/}))
    const dateLink = within(await screen.findByRole('region', {name: 'Details'}))
      .getByRole('link', {name: 'Sat, 1 June 2024 at 12:00'})
    await waitFor(() => {
      const bottom = toolbar.getBoundingClientRect().bottom
      expect(bottom).toBeLessThanOrEqual(document.querySelector('.viewer-media')!.getBoundingClientRect().bottom)
      expect(bottom).toBeLessThanOrEqual(dateLink.getBoundingClientRect().top)
    })
    viewer.unmount()
    const home = renderGallery('/')
    await userEvent.click(screen.getByRole('button', {name: 'Settings'}))
    const labels = screen.getByRole('checkbox', {name: 'Names under buttons'}) as HTMLInputElement
    expect(labels.checked).toBe(true)
    await userEvent.click(labels)
    expect(JSON.parse(localStorage.getItem('gallery-single-view')!).state.toolLabels).toBe(false)
    home.unmount()
    renderGallery('/view/photo-0')
    await screen.findByRole('img', {name: 'Trips/Summer image.jpg'})
    const box = screen.getByRole('button', {name: 'Similar'}).getBoundingClientRect()
    expect(box.width).toBe(48)
    expect(box.height).toBe(48)
  })

  /** A touch leaves no hover-only selection circle or shade on the photo under the finger. */
  it('shows the hover-only tile marks only where the pointer can hover', async () => {
    seed()
    renderGallery('/photos?q=')
    await findTile('photo-0')
    const styleRules = (list: CSSRuleList): CSSStyleRule[] => [...list].flatMap(rule =>
      rule instanceof CSSStyleRule ? [rule] : rule instanceof CSSGroupingRule ? styleRules(rule.cssRules) : [])
    const hovers = [...document.styleSheets].flatMap(sheet => styleRules(sheet.cssRules))
      .filter(rule => rule.selectorText.includes('.tile:hover'))
    expect(hovers.length).toBeGreaterThan(0)
    for (const rule of hovers) expect((rule.parentRule as CSSMediaRule | null)?.conditionText).toBe('(hover: hover)')
  })

  /** All five phone viewer tools share one row. */
  it('keeps the five viewer tools on one row at 390 px', async () => {
    await page.viewport(390, 844)
    seed()
    window.__homeGallery!.sources = [{indexName: 'Camera roll', downloadable: true}]
    renderGallery('/view/photo-0')
    await screen.findByRole('img', {name: 'Trips/Summer image.jpg'})
    const toolbar = screen.getByRole('toolbar', {name: 'Tools'})
    await within(toolbar).findByRole('link', {name: 'Download'})
    const tools = Array.from(toolbar.querySelectorAll('button, a'))
    expect(tools.map(tool => tool.textContent)).toEqual(['Share', 'Comment', 'Edit tags', 'Similar', 'Download'])
    expect(new Set(tools.map(tool => Math.round(tool.getBoundingClientRect().top))).size).toBe(1)
  })

  /** A group's bar begins with Back on a phone too, and the bottom bar stays on Browse. */
  it('begins a group bar with Back and keeps Browse current', async () => {
    await page.viewport(390, 844)
    seed()
    window.__homeGallery!.searchQuery = 'tag:summer'
    window.__homeGallery!.searchPage!.title = 'Tag summer'
    renderGallery('/photos?q=tag%3Asummer')
    await findTile('photo-0')
    const bar = document.querySelector('.gallery-bar')!
    expect(bar.querySelector('button')!.getAttribute('aria-label')).toBe('Back')
    expect(bar.querySelector('.page-title')!.textContent).toBe('Tag summer · 2 photos')
    const tabs = screen.getByRole('navigation', {name: 'Main'})
    expect(within(tabs).getByRole('button', {name: 'Browse'}).getAttribute('aria-current')).toBe('page')
    expect(within(tabs).getByRole('button', {name: 'Photos'}).getAttribute('aria-current')).toBeNull()
  })

  /** All photos in another order are still all photos. */
  it('keeps Photos current while all photos are sorted', async () => {
    await page.viewport(390, 844)
    seed()
    window.__homeGallery!.searchQuery = 'order by filename asc'
    renderGallery('/photos?q=order+by+filename+asc')
    await findTile('photo-0')
    const tabs = screen.getByRole('navigation', {name: 'Main'})
    expect(within(tabs).getByRole('button', {name: 'Photos'}).getAttribute('aria-current')).toBe('page')
    expect(within(tabs).getByRole('button', {name: 'Browse'}).getAttribute('aria-current')).toBeNull()
    expect(screen.queryByRole('button', {name: 'Back'})).toBeNull()
  })

  /** Back from a group opened by its link goes to the group's category, by button or Escape. */
  it.each([
    ['face:seed.1', '/browse/people'], ['(tag:"person/Anna")', '/browse/people'], ['person:m1', '/browse/people'],
    ['path:"Trips/Summer"', '/browse/albums'], ['(year:2024) (tag:summer)', '/browse/albums'],
    ['tag:"journey/2024/Rome"', '/browse/trips'], ['city:Paris', '/browse/places'], ['story:x', '/browse/stories'],
    ['year:2024', '/browse/years'], ['path:"Trash"', '/photos'], ['tag:"notes about face: paint"', '/browse/albums'],
  ])('leads back from a linked %s list to %s', async (query, target) => {
    seed()
    // A category the gallery does not have leads on to the first one it has.
    worker.use(http.get('*/api/suggest.json', () => HttpResponse.json({offset: 0, total: 0, sections: [], groups: [],
      categories: ['years', 'people', 'stories', 'trips', 'albums', 'places'].map(key => ({key, title: key, count: 1, query: ''}))})))
    window.__homeGallery!.searchQuery = query
    for (const leave of [() => userEvent.click(screen.getByRole('button', {name: 'Back'})),
      () => userEvent.keyboard('{Escape}')]) {
      const view = renderGallery(`/photos?${new URLSearchParams({q: query})}`)
      await findTile('photo-0')
      await leave()
      await waitFor(() => expect(screen.getByLabelText('Current URL').textContent).toBe(target))
      view.unmount()
    }
  })

  /** A face box's old link is the same page, and a face that is gone says so instead of an empty query. */
  it('says that a person was sorted anew, with a way back to People', async () => {
    window.__homeGallery = {}
    worker.use(http.get('*/api/search.json', () => HttpResponse.json(searchPage([]))))
    renderGallery('/faces/seed/1')
    expect(await screen.findByText('The gallery sorted the faces again. Look for this person in People.')).toBeTruthy()
    expect(screen.getByLabelText('Current URL').textContent).toBe('/photos?q=face%3Aseed.1')
    expect(screen.queryByText(/no photos here/)).toBeNull()
    await userEvent.click(screen.getByRole('button', {name: 'Back to People'}))
    await waitFor(() => expect(screen.getByLabelText('Current URL').textContent).toBe('/browse/people'))
  })

  /** A person's bar shows their face, and the title gives or changes their name. */
  it('shows the face of a person and names them in the title', async () => {
    seed()
    window.__homeGallery!.searchQuery = 'face:seed.1'
    Object.assign(window.__homeGallery!.searchPage!, {title: 'Unnamed person', nameable: true, face: 'seed.1'})
    const view = renderGallery('/photos?q=face%3Aseed.1')
    await findTile('photo-0')
    expect(document.querySelector('.gallery-bar img.avatar')!.getAttribute('src')).toMatch(/\/files\/faces\/seed\.1$/)
    expect(document.querySelector('.page-title button')!.textContent).toBe('Name this person')
    expect(screen.queryByText('Unnamed person')).toBeNull()
    view.unmount()
    window.__homeGallery!.searchQuery = '(tag:"person/Anna")'
    Object.assign(window.__homeGallery!.searchPage!, {title: 'Anna', name: 'Anna', nameable: true})
    renderGallery(`/photos?${new URLSearchParams({q: '(tag:"person/Anna")'})}`)
    await findTile('photo-0')
    expect(document.querySelector('.page-title')!.textContent).toBe('Anna · 2 photos')
    expect(document.querySelector('.page-title button')!.getAttribute('title')).toBe('Rename')
    // The count follows a short name at once, and the name keeps a finger's target.
    const name = document.querySelector('.name-person .title-text')!.getBoundingClientRect()
    expect(document.querySelector('.count-separator')!.parentElement!.getBoundingClientRect().left - name.right)
      .toBeLessThanOrEqual(1)
    expect(document.querySelector('.name-person')!.getBoundingClientRect().height).toBeGreaterThanOrEqual(44)
    // On a phone the count stands right below the name.
    await page.viewport(390, 844)
    const count = document.querySelector('.page-title small')!.getBoundingClientRect()
    expect(count.top - document.querySelector('.name-person .title-text')!.getBoundingClientRect().bottom)
      .toBeLessThanOrEqual(2)
    await page.viewport(1000, 700)
  })

  /** Touch screens hide the Shortcuts button; keyboards and remotes keep it. */
  it('hides the Shortcuts button only for a coarse pointer', async () => {
    seed()
    renderGallery('/view/photo-0')
    const button = await screen.findByRole('button', {name: 'Shortcuts'})
    const styleRules = (list: CSSRuleList): CSSStyleRule[] => [...list].flatMap(rule =>
      rule instanceof CSSStyleRule ? [rule] : rule instanceof CSSGroupingRule ? styleRules(rule.cssRules) : [])
    const hides = [...document.styleSheets].flatMap(sheet => styleRules(sheet.cssRules))
      .filter(rule => button.matches(rule.selectorText) && rule.style.display === 'none')
    expect(hides.map(rule => (rule.parentRule as CSSMediaRule | null)?.conditionText)).toEqual(['(pointer: coarse)'])
  })

  /** Technical details keeps the disclosure marker that shows it opens. */
  it('marks Technical details as a disclosure', async () => {
    seed()
    renderGallery('/view/photo-0')
    await screen.findByRole('img', {name: 'Trips/Summer image.jpg'})
    await userEvent.click(within(screen.getByRole('toolbar', {name: 'Tools'})).getByRole('button', {name: /^Details/}))
    const summary = within(await screen.findByRole('region', {name: 'Details'})).getByText('Technical details')
    expect(getComputedStyle(summary).display).toBe('list-item')
  })

  /** A panel opened over the details leaves the photo above the date. */
  it.each([[390, 844], [1000, 700]])('keeps the details below the photo with Shortcuts open at %i px', async (width, height) => {
    await page.viewport(width, height)
    seed()
    renderGallery('/view/photo-0')
    await screen.findByRole('img', {name: 'Trips/Summer image.jpg'})
    const toolbar = screen.getByRole('toolbar', {name: 'Tools'})
    await userEvent.click(within(toolbar).getByRole('button', {name: /^Details/}))
    const dateLink = within(await screen.findByRole('region', {name: 'Details'}))
      .getByRole('link', {name: 'Sat, 1 June 2024 at 12:00'})
    await userEvent.click(screen.getByRole('button', {name: 'Shortcuts'}))
    await screen.findByRole('complementary', {name: 'Shortcuts panel'})
    await waitFor(() => {
      const top = dateLink.getBoundingClientRect().top
      expect(document.querySelector('.viewer-media')!.getBoundingClientRect().bottom).toBeLessThanOrEqual(top)
      expect(toolbar.getBoundingClientRect().bottom).toBeLessThanOrEqual(top)
    })
  })

  /** Video tools clear the native controls at the bottom edge. */
  it('keeps the open toolbox above native video controls', async () => {
    await page.viewport(390, 844)
    seed()
    worker.use(http.get('*/api/entry/:id', () => HttpResponse.json(imageEntry({
      id: 'photo-0', type: 'video', duration: 1, previews: ['video-preview-720.mp4'],
    }))))
    renderGallery('/view/photo-0')
    await waitFor(() => expect(document.querySelector('video')).toBeTruthy())
    const toolbar = screen.getByRole('toolbar', {name: 'Tools'})
    expect(document.querySelector('.viewer')!.getBoundingClientRect().bottom -
      toolbar.getBoundingClientRect().bottom).toBeGreaterThanOrEqual(72)
  })

  /** List, viewer and slideshow bars omit Return; viewer Escape restores the list. */
  it('keeps Photos without Return in the bar and leaves the viewer with Escape', async () => {
    seed()
    renderGallery('/photos?q=')
    await findTile('photo-0')
    expect(screen.queryByRole('button', {name: 'Return'})).toBeNull()
    expect(screen.getByRole('button', {name: 'Photos'})).toBeTruthy()
    await userEvent.click(tile('photo-0')!)
    await screen.findByRole('img', {name: 'Trips/Summer image.jpg'})
    expect(screen.queryByRole('button', {name: 'Return'})).toBeNull()
    expect(screen.getByRole('button', {name: 'Photos'})).toBeTruthy()
    await userEvent.keyboard('{Escape}')
    await waitFor(() => expect(screen.getByLabelText('Current URL').textContent).toBe('/photos?q='))
    await findTile('photo-0')
    await userEvent.click(screen.getByRole('button', {name: 'Play slideshow'}))
    await screen.findByRole('main', {name: 'Slideshow'})
    expect(screen.queryByRole('button', {name: 'Return'})).toBeNull()
    expect(screen.getByRole('button', {name: 'Photos'})).toBeTruthy()
  })

  it('opens one inline Search field at desktop width', async () => {
    await page.viewport(1200, 800)
    seed(30)
    renderGallery('/')
    expect(screen.queryByRole('textbox')).toBeNull()
    await userEvent.click(await screen.findByRole('button', {name: 'Search'}))
    const input = screen.getByRole('textbox', {name: 'Search photos, tags, places'})
    expect(document.activeElement).toBe(input)
    expect(screen.getAllByRole('textbox')).toHaveLength(1)
    expect(screen.queryByRole('complementary')).toBeNull()
    expect(await screen.findByRole('heading', {name: 'Tags'})).toBeTruthy()
  })

  it('keeps phone viewer tools above the photo and supports sheet drag and keyboard-size viewports', async () => {
    await page.viewport(390, 844)
    seed()
    renderGallery('/view/photo-0')
    await screen.findByRole('img', {name: 'Trips/Summer image.jpg'})
    const height = document.querySelector('.viewer')!.getBoundingClientRect().height
    expect(document.querySelector('.gallery-bar')!.getBoundingClientRect().top).toBe(0)
    expect(document.querySelector('.status-strip')).toBeNull()
    await menuAction('Edit tags')
    const panel = screen.getByRole('complementary', {name: 'Edit tags panel'})
    await waitFor(() => expect(Math.round(panel.getBoundingClientRect().height)).toBe(422))
    expect(document.querySelector('.viewer')!.getBoundingClientRect().height).toBe(height)
    await userEvent.dragAndDrop(screen.getByRole('button', {name: 'Expand panel'}),
      screen.getByRole('button', {name: 'Photos'}))
    await waitFor(() => expect(panel.getBoundingClientRect().height).toBeGreaterThan(700))
    await userEvent.click(screen.getByRole('combobox', {name: 'Add tag'}))
    await page.viewport(390, 430)
    for (const name of ['Add', 'Done']) {
      const box = screen.getByRole('button', {name}).getBoundingClientRect()
      expect(box.top).toBeGreaterThanOrEqual(56)
      expect(box.bottom).toBeLessThanOrEqual(430)
    }
    await userEvent.click(screen.getByRole('button', {name: 'Done'}))
    await userEvent.click(screen.getByRole('button', {name: 'Photos'}))
    await userEvent.click(await screen.findByRole('button', {name: 'Search'}))
    expect(document.activeElement).toBe(screen.getByRole('textbox', {name: 'Search photos, tags, places'}))
  })

  it('keeps the phone tag sheet at half height while typing', async () => {
    await page.viewport(390, 844)
    seed()
    renderGallery('/view/photo-0')
    await screen.findByRole('img', {name: 'Trips/Summer image.jpg'})
    await menuAction('Edit tags')
    const panel = screen.getByRole('complementary', {name: 'Edit tags panel'})
    await waitFor(() => expect(Math.round(panel.getBoundingClientRect().height)).toBe(422))
    await userEvent.click(screen.getByRole('combobox', {name: 'Add tag'}))
    expect(Math.round(panel.getBoundingClientRect().height)).toBe(422)
    expect(document.querySelector('.viewer-media')!.getBoundingClientRect().height).toBeGreaterThan(0)
    await page.viewport(390, 430)
    await userEvent.click(screen.getByRole('combobox', {name: 'Add tag'}))
    for (const name of ['Add', 'Done']) {
      const box = screen.getByRole('button', {name}).getBoundingClientRect()
      expect(box.top).toBeGreaterThanOrEqual(56)
      expect(box.bottom).toBeLessThanOrEqual(430)
    }
  })

  it('returns to the viewed row and its query after browsing a photo', async () => {
    seed(100)
    const photos = window.__homeGallery!.searchPage!
    worker.use(http.get('*/api/search.json', ({request}) => HttpResponse.json(
      new URL(request.url).searchParams.get('q') === 'tag:summer' ? photos : searchPage([item()]))))
    window.__homeGallery!.searchQuery = 'tag:summer'
    const {router} = renderGallery('/search/tag%3Asummer')
    const scroll = screen.getByLabelText('Photo stream')
    act(() => { scroll.scrollTop = 1600; fireEvent.scroll(scroll) })
    await userEvent.click(await findTile('photo-20'))
    await screen.findByRole('img', {name: 'Trips/Summer image.jpg'})
    const viewer = screen.getByLabelText('Current URL').textContent
    await menuAction('Similar')
    await waitFor(() => expect(screen.getByLabelText('Current URL').textContent).toBe('/similar/photo-20'))
    await act(() => router.navigate(-1))
    await waitFor(() => expect(screen.getByLabelText('Current URL').textContent).toBe(viewer))
    await menuAction(/^Details/)
    await userEvent.click(await screen.findByRole('button', {name: 'Show on map'}))
    await waitFor(() => expect(screen.getByLabelText('Current URL').textContent).toBe('/map?lat=0&lng=0&zoom=14&q=tag%3Asummer'))
    await act(() => router.navigate(-1))
    await waitFor(() => expect(screen.getByLabelText('Current URL').textContent).toBe(viewer))
    await userEvent.keyboard('{Escape}')
    await waitFor(() => expect(screen.getByLabelText('Current URL').textContent).toBe('/search/tag%3Asummer'))
    await waitFor(() => expect(screen.getByLabelText('Photo stream').scrollTop).toBeGreaterThan(0))
    const restored = tile('photo-20')!.getBoundingClientRect()
    const viewport = screen.getByLabelText('Photo stream').getBoundingClientRect()
    expect(restored.top).toBeGreaterThanOrEqual(viewport.top)
    expect(restored.bottom).toBeLessThanOrEqual(viewport.bottom)
  })

  it('restores the grid scroll exactly when the viewer closes without stepping', async () => {
    seed(100)
    renderGallery('/photos?q=')
    const scroll = await screen.findByLabelText('Photo stream')
    await findTile('photo-0')
    act(() => { scroll.scrollTop = 1637; fireEvent.scroll(scroll) })
    const before = scroll.scrollTop
    const box = scroll.getBoundingClientRect()
    const middle = tiles('photo-').find(button => {
      const {top} = button.getBoundingClientRect()
      return top > box.top + box.height / 3 && top < box.bottom - box.height / 3
    })!
    await userEvent.click(middle)
    await screen.findByRole('img', {name: 'Trips/Summer image.jpg'})
    await userEvent.keyboard('{Escape}')
    await waitFor(() => expect(screen.getByLabelText('Current URL').textContent).toBe('/photos?q='))
    await waitFor(() => expect(Math.abs(screen.getByLabelText('Photo stream').scrollTop - before)).toBeLessThanOrEqual(1))
  })

  /** Returning from a paged viewer restores an ID inside a different bounded window. */
  it('returns to a late photo after the server replaces its six-hundred item window', async () => {
    await page.viewport(1000, 700)
    seed(600)
    window.__homeGallery!.searchQuery = 'tag:summer'
    window.__homeGallery!.searchPage!.total = 800
    const anchors: string[] = []
    worker.use(http.get('*/api/search.json', async ({request}) => {
      const params = new URL(request.url).searchParams
      const id = params.get('around') || ''
      anchors.push(id)
      if (id) await delay(150)
      const offset = id ? Math.floor(Number(id.split('-')[1]) / 200) * 200 : Number(params.get('offset'))
      return HttpResponse.json(searchPage(Array.from({length: 200}, (_, index) =>
        item({id: `photo-${offset + index}`})), offset, 800))
    }))
    renderGallery('/photos?q=tag%3Asummer')
    const scroll = screen.getByLabelText('Photo stream')
    act(() => { scroll.scrollTop = scroll.scrollHeight * .85; fireEvent.scroll(scroll) })
    const button = Array.from(screen.getAllByRole('button', {name: /^Open /})).find(button => {
      const box = button.getBoundingClientRect()
      const view = scroll.getBoundingClientRect()
      return box.top >= view.top && box.bottom <= view.bottom
    })!
    await userEvent.click(button)
    await screen.findByRole('img', {name: 'Trips/Summer image.jpg'})
    ;(document.activeElement as HTMLElement)?.blur()
    await userEvent.keyboard('{End}')
    await waitFor(() => expect(screen.getByLabelText('Current URL').textContent)
      .toBe('/view/photo-799?q=tag%3Asummer'))
    await userEvent.keyboard('{Escape}')
    await waitFor(() => {
      const restored = tile('photo-799')!
      const box = restored.getBoundingClientRect()
      const viewport = screen.getByLabelText('Photo stream').getBoundingClientRect()
      expect(box.top).toBeGreaterThanOrEqual(viewport.top - 2)
      expect(box.bottom).toBeLessThanOrEqual(viewport.bottom + 2)
      expect(document.activeElement).toBe(restored)
    })
    expect(anchors.some(id => Number(id.split('-')[1]) >= 400)).toBe(true)
  })

  /** The first page's load cannot supersede restoration of a deep bounded stream. */
  it.each([false, true])('returns from the first page to a deep stream (different search: %s)', async changedQuery => {
    await page.viewport(1000, 700)
    seed(600)
    window.__homeGallery!.searchQuery = 'tag:summer'
    window.__homeGallery!.searchPage!.total = 1000
    const requests: URLSearchParams[] = []
    worker.use(http.get('*/api/search.json', async ({request}) => {
      const params = new URL(request.url).searchParams
      requests.push(params)
      const id = params.get('around') || ''
      if (id) await delay(150)
      const offset = id ? Math.floor(Number(id.split('-')[1]) / 200) * 200 : Number(params.get('offset'))
      const limit = Number(params.get('limit')) || 200
      return HttpResponse.json(searchPage(Array.from({length: limit}, (_, index) =>
        item({id: `photo-${offset + index}`})), offset, 1000))
    }))
    const {router} = renderGallery('/photos?q=tag%3Asummer')
    const scroll = screen.getByLabelText('Photo stream')
    act(() => { scroll.scrollTop = scroll.scrollHeight * .85; fireEvent.scroll(scroll) })
    const card = Array.from(screen.getAllByRole('button', {name: /^Open /})).find(button => {
      const box = button.getBoundingClientRect()
      const viewport = scroll.getBoundingClientRect()
      return box.top >= viewport.top && box.bottom <= viewport.bottom
    })!
    const id = card.closest<HTMLElement>('[data-photo]')!.dataset.photo!
    card.focus()
    act(() => { fireEvent.click(screen.getByRole('button', {name: 'Browse'})) })
    await screen.findByRole('heading', {name: '2024'})
    if (changedQuery) {
      await userEvent.click(screen.getByRole('button', {name: 'Search'}))
      await userEvent.fill(screen.getByRole('textbox'), 'tag:winter')
      await userEvent.keyboard('{Enter}')
      await waitFor(() => expect(screen.getByLabelText('Current URL').textContent).toBe('/search/tag%3Awinter'))
      await act(() => router.navigate(-1))
      await act(() => router.navigate(-1))
      await screen.findByRole('heading', {name: '2024'})
    }
    await act(() => router.navigate(-1))
    await waitFor(() => expect(screen.getByLabelText('Current URL').textContent).toBe('/photos?q=tag%3Asummer'))
    await waitFor(() => {
      const restored = tile(id)!
      const box = restored.getBoundingClientRect()
      const viewport = screen.getByLabelText('Photo stream').getBoundingClientRect()
      expect(box.top).toBeGreaterThanOrEqual(viewport.top - 2)
      expect(box.bottom).toBeLessThanOrEqual(viewport.bottom + 2)
      expect(document.activeElement).toBe(restored)
    })
    expect(requests.some(params => params.get('q') === 'tag:summer' &&
      Number(params.get('around')?.split('-')[1]) >= 400)).toBe(true)
  })

  /** Search restores its 300th photo, also after a different query. */
  it('returns to the 300th photo opened from a search', async () => {
    await page.viewport(1000, 700)
    window.__homeGallery = {}
    worker.use(http.get('*/api/search.json', ({request}) => {
      const params = new URL(request.url).searchParams
      const id = params.get('around') || ''
      const offset = id ? Math.floor(Number(id.split('-')[1]) / 200) * 200 : Number(params.get('offset'))
      return HttpResponse.json(searchPage(Array.from({length: 200}, (_, index) =>
        item({id: `photo-${offset + index}`})), offset, 1000))
    }))
    const {router} = renderGallery('/search/tag%3Asummer')
    await findTile('photo-0')
    const scroll = screen.getByLabelText('Photo stream')
    while (!tile('photo-299')) {
      act(() => { scroll.scrollTop += scroll.clientHeight; fireEvent.scroll(scroll) })
      await delay(50)
    }
    const open = async () => {
      const stream = screen.getByLabelText('Photo stream')
      act(() => {
        stream.scrollTop += tile('photo-299')!.getBoundingClientRect().top - stream.getBoundingClientRect().top
        fireEvent.scroll(stream)
      })
      act(() => tile('photo-299')!.click())
      await waitFor(() => expect(screen.getByLabelText('Current URL').textContent)
        .toBe('/view/photo-299?q=tag%3Asummer'))
    }
    const inView = (id: string) => waitFor(() => {
      expect(screen.getByLabelText('Current URL').textContent).toBe('/search/tag%3Asummer')
      const box = tile(id)!.getBoundingClientRect()
      const viewport = screen.getByLabelText('Photo stream').getBoundingClientRect()
      expect(box.top).toBeGreaterThanOrEqual(viewport.top - 2)
      expect(box.bottom).toBeLessThanOrEqual(viewport.bottom + 2)
    })
    await open()
    await userEvent.keyboard('{Escape}')
    await inView('photo-299')
    await userEvent.click(screen.getByRole('textbox'))
    await userEvent.fill(screen.getByRole('textbox'), 'tag:winter')
    const top = screen.getByLabelText('Photo stream').getBoundingClientRect().top
    const first = tiles('photo-').find(button => button.getBoundingClientRect().top >= top)!
      .closest<HTMLElement>('[data-photo]')!.dataset.photo!
    await userEvent.keyboard('{Enter}')
    await waitFor(() => expect(screen.getByLabelText('Current URL').textContent).toBe('/search/tag%3Awinter'))
    await act(() => router.navigate(-1))
    await inView(first)
  })

  /** Direct disjoint searches restore the saved result page, relative position and card focus. */
  it('returns from a disjoint search to the original deep result card', async () => {
    await page.viewport(1000, 700)
    seed(600)
    window.__homeGallery!.searchQuery = 'tag:A'
    window.__homeGallery!.searchPage = searchPage(Array.from({length: 600}, (_, index) =>
      item({id: `a-${index}`})), 0, 1000)
    worker.use(http.get('*/api/search.json', async ({request}) => {
      const params = new URL(request.url).searchParams
      const first = params.get('q') === 'tag:A'
      const around = params.get('around') || ''
      if (around) await delay(100)
      const offset = around ? Math.floor(Number(around.split('-')[1]) / 200) * 200 : Number(params.get('offset'))
      return HttpResponse.json(searchPage(Array.from({length: 200}, (_, index) =>
        item({id: `${first ? 'a' : 'b'}-${offset + index}`})), offset, first ? 1000 : 200))
    }))
    const {router} = renderGallery('/search/tag%3AA')
    const stream = screen.getByLabelText('Photo stream')
    act(() => { stream.scrollTop = stream.scrollHeight * .85; fireEvent.scroll(stream) })
    await userEvent.click(screen.getByRole('textbox'))
    await userEvent.fill(screen.getByRole('textbox'), 'tag:B')
    const card = screen.getAllByRole('button', {name: /^Open /}).find(button => {
      const box = button.getBoundingClientRect()
      const viewport = stream.getBoundingClientRect()
      return box.top >= viewport.top && box.bottom <= viewport.bottom
    })!
    const id = card.closest<HTMLElement>('[data-photo]')!.dataset.photo!
    const delta = card.getBoundingClientRect().top - stream.getBoundingClientRect().top
    card.focus()
    act(() => { fireEvent.submit(document.querySelector('.search-form')!) })
    await findTile('b-0')
    expect(screen.getByLabelText('Current URL').textContent).toBe('/search/tag%3AB')
    await act(() => router.navigate(-1))
    await waitFor(() => {
      expect(screen.getByLabelText('Current URL').textContent).toBe('/search/tag%3AA')
      const current = tile(id)!
      expect(Math.round(current.getBoundingClientRect().top - screen.getByLabelText('Photo stream').getBoundingClientRect().top))
        .toBe(Math.round(delta))
      expect(document.activeElement).toBe(current)
    })
  })

  /** Deleting earlier photos during reload cannot replace a live visible ID with an empty numeric page. */
  it('retains the visible scoped photo after earlier photos are deleted on reload', async () => {
    await page.viewport(1000, 700)
    class Source {
      static current: Source
      onmessage: ((event: {data: string}) => void) | null = null
      constructor() { Source.current = this }
      close() {}
    }
    vi.stubGlobal('EventSource', Source)
    window.__homeGallery = {searchQuery: 'tag:A', searchPage: searchPage(Array.from({length: 200}, (_, index) =>
      item({id: `a-${800 + index}`})), 800, 1000)}
    const requests: URLSearchParams[] = []
    let deleted = false
    worker.use(http.get('*/api/search.json', async ({request}) => {
      const params = new URL(request.url).searchParams
      requests.push(params)
      const removed = deleted ? 500 : 0
      const total = 1000 - removed
      const id = params.get('around')
      const rank = id ? Number(id.split('-')[1]) - removed : Number(params.get('offset'))
      const offset = id ? Math.floor(rank / 200) * 200 : rank
      await delay(100)
      return HttpResponse.json(searchPage(Array.from({length: Math.max(0, Math.min(200, total - offset))}, (_, index) =>
        item({id: `a-${removed + offset + index}`})), offset, total))
    }))
    renderGallery('/photos?q=tag%3AA')
    const stream = screen.getByLabelText('Photo stream')
    act(() => { stream.scrollTop = 250; fireEvent.scroll(stream) })
    const card = screen.getAllByRole('button', {name: /^Open /}).find(button => {
      const box = button.getBoundingClientRect()
      const viewport = stream.getBoundingClientRect()
      return box.top >= viewport.top && box.bottom <= viewport.bottom
    })!
    const id = card.closest<HTMLElement>('[data-photo]')!.dataset.photo!
    card.focus()
    const delta = card.getBoundingClientRect().top - stream.getBoundingClientRect().top
    deleted = true
    act(() => Source.current.onmessage!({data: JSON.stringify({type: 'server', action: 'databaseReloaded'})}))
    await waitFor(() => {
      expect(screen.getByRole('slider').getAttribute('max')).toBe('500')
      const current = tile(id)!
      expect(Math.round(current.getBoundingClientRect().top - stream.getBoundingClientRect().top)).toBe(Math.round(delta))
      expect(document.activeElement).toBe(current)
      expect(requests.some(params => params.get('q') === 'tag:A' && params.get('around')?.startsWith('a-8'))).toBe(true)
    })
    expect(screen.getByLabelText('Current URL').textContent).toBe('/photos?q=tag%3AA')
  })

  it('opens the standalone map from Menu', async () => {
    seed()
    renderGallery('/photos?q=tag%3Asummer')
    await userEvent.click(await screen.findByRole('button', {name: 'Actions'}))
    await userEvent.click(screen.getByRole('button', {name: 'Show on map'}))
    await waitFor(() => expect(screen.getByLabelText('Current URL').textContent).toBe('/map?q=tag%3Asummer'))
    await menuAction('Show photos')
    await waitFor(() => expect(screen.getByLabelText('Current URL').textContent).toBe('/photos?q=tag%3Asummer'))
  })

  it('renders tools after a fileless entry arrives', async () => {
    seed()
    worker.use(http.get('*/api/entry/:id', () =>
      HttpResponse.json(imageEntry({id: 'photo-0', files: undefined, description: 'Fileless entry loaded'}))))
    renderGallery('/view/photo-0')
    await menuAction(/^Details/)
    await screen.findByText('Fileless entry loaded')
    expect(screen.getByRole('button', {name: 'Share'})).toBeTruthy()
    expect(screen.queryByRole('link', {name: /Download/})).toBeNull()
    expect(screen.queryByRole('alert')).toBeNull()
  })

  it('titles every icon button with its label on the group page and in the viewer', async () => {
    seed()
    const titled = () => {
      const buttons = Array.from(document.querySelectorAll('button.icon'))
      expect(buttons.length).toBeGreaterThan(2)
      buttons.forEach(button => expect(button.getAttribute('title')).toBe(button.getAttribute('aria-label')))
    }
    const {unmount} = renderGallery('/photos')
    await screen.findAllByRole('button', {name: /^Open /})
    titled()
    unmount()
    renderGallery('/view/photo-0')
    await screen.findByRole('img', {name: 'Trips/Summer image.jpg'})
    titled()
  })

  /** A signed-in user gets account links and their picture on Settings. */
  it('links a signed-in user to the account page and shows their picture on Settings', async () => {
    seed()
    window.__homeGallery!.user = {username: 'anna', picture: 'ab/cd/abcd-image-preview-128.jpg'}
    const home = renderGallery('/')
    const settings = await screen.findByRole('button', {name: 'Settings'})
    expect(settings.querySelector('img')!.getAttribute('src')).toMatch(/\/files\/ab\/cd\/abcd-image-preview-128\.jpg$/)
    await userEvent.click(settings)
    expect(screen.getByRole('link', {name: 'Account'}).getAttribute('href')).toMatch(/\/auth\/$/)
    home.unmount()
    renderGallery('/view/photo-0')
    await screen.findByRole('img', {name: 'Trips/Summer image.jpg'})
    expect((await screen.findByRole('link', {name: 'Use as my picture'})).getAttribute('href'))
      .toMatch(/\/auth\/\?picture=photo-0$/)
  })

  /** A share viewer gets a sign-out form and no account, edit, or share actions. */
  it('offers a share viewer a sign out and no account link', async () => {
    seed()
    window.__homeGallery!.shareSession = true
    const home = renderGallery('/')
    await userEvent.click(await screen.findByRole('button', {name: 'Settings'}))
    const form = screen.getByRole('button', {name: 'Sign out'}).closest('form')!
    expect(form.getAttribute('method')).toBe('post')
    expect(form.getAttribute('action')).toMatch(/\/auth\/logout$/)
    expect(screen.queryByRole('link', {name: 'Account'})).toBeNull()
    expect(screen.queryByRole('button', {name: 'Users'})).toBeNull()
    expect(screen.queryByRole('button', {name: 'Plugins'})).toBeNull()
    home.unmount()
    const photos = renderGallery('/photos')
    expect(await screen.findByRole('button', {name: 'Actions'})).toBeTruthy()
    expect(check('photo-0')).toBeNull()
    photos.unmount()
    const viewer = renderGallery('/view/photo-0')
    await screen.findByRole('img', {name: 'Trips/Summer image.jpg'})
    expect(screen.queryByRole('button', {name: 'Share'})).toBeNull()
    expect(screen.queryByRole('button', {name: 'Edit tags'})).toBeNull()
    await userEvent.click(screen.getByRole('button', {name: /^Details/}))
    expect(screen.queryByLabelText('Add a comment')).toBeNull()
    expect(screen.queryByRole('button', {name: 'Post'})).toBeNull()
    viewer.unmount()
  })

  /** An unsigned viewer gets no account, picture or sign-out links. */
  it('offers no account links without a signed-in user', async () => {
    seed()
    const home = renderGallery('/')
    const settings = await screen.findByRole('button', {name: 'Settings'})
    expect(settings.querySelector('img')).toBeNull()
    await userEvent.click(settings)
    expect(screen.queryByRole('link', {name: 'Account'})).toBeNull()
    expect(screen.queryByRole('button', {name: 'Sign out'})).toBeNull()
    expect(screen.queryByRole('button', {name: 'Users'})).toBeNull()
    home.unmount()
    renderGallery('/view/photo-0')
    await screen.findByRole('img', {name: 'Trips/Summer image.jpg'})
    expect(screen.getByRole('button', {name: 'Share'})).toBeTruthy()
    expect(screen.queryByRole('link', {name: 'Use as my picture'})).toBeNull()
  })

  it.each([1, '00:00:01.000000000'])('renders video Details for stored duration %s', async duration => {
    seed()
    worker.use(http.get('*/api/entry/:id', () => HttpResponse.json(imageEntry({
      id: 'photo-0', type: 'video', duration, previews: ['video-preview-720.mp4'],
    }))))
    renderGallery('/view/photo-0')
    await menuAction(/^Details/)
    expect(await screen.findByText('Duration 00:01')).toBeTruthy()
  })

  /** Account accepts only an image with a 128 px preview, so other entries offer no picture link. */
  it.each([
    ['a video', {type: 'video' as const, duration: 1, previews: ['video-preview-720.mp4']}, 'Duration 00:01'],
    ['an image without a 128 px preview', {previews: ['image-preview-1024.jpg']}, 'Summer image.jpg'],
  ])('offers no picture link for %s', async (_, entry, detail) => {
    seed()
    window.__homeGallery!.user = {username: 'anna'}
    worker.use(http.get('*/api/entry/:id', () => HttpResponse.json(imageEntry({id: 'photo-0', ...entry}))))
    renderGallery('/view/photo-0')
    await menuAction(/^Details/)
    expect(await screen.findAllByText(new RegExp(detail))).not.toHaveLength(0)
    expect(screen.queryByRole('link', {name: 'Use as my picture'})).toBeNull()
  })

  it('restarts idle fade when a playing video changes to a photo', async () => {
    seed()
    worker.use(http.get('*/api/entry/:id', ({params}) => HttpResponse.json(imageEntry({
      id: String(params.id), type: params.id === 'photo-0' ? 'video' : 'image',
      previews: params.id === 'photo-0' ? ['video-preview-720.mp4'] : item().previews,
    }))))
    renderGallery('/view/photo-0')
    await waitFor(() => expect(document.querySelector('video')).toBeTruthy())
    act(() => fireEvent.play(document.querySelector('video')!))
    await waitFor(() => expect(screen.queryByRole('button', {name: /^Share$/})).toBeNull())
    await userEvent.keyboard('{ArrowRight}')
    await screen.findByRole('img', {name: 'Trips/Summer image.jpg'})
    await waitFor(() => expect(screen.getByRole('button', {name: /^Share$/})).toBeTruthy())
    await waitFor(() => expect(screen.queryByRole('button', {name: /^Share$/})).toBeNull(), {timeout: 3000})
  })

  it('fades idle viewer chrome, removes its focus targets, and restores it by keyboard', async () => {
    seed()
    renderGallery('/view/photo-0')
    await screen.findByRole('img', {name: 'Trips/Summer image.jpg'})
    await userEvent.click(screen.getByRole('button', {name: 'Next photo'}))
    await waitFor(() => expect(screen.getByLabelText('Current URL').textContent).toBe('/view/photo-1'))
    await waitFor(() => expect(screen.queryByRole('button', {name: /^Share$/})).toBeNull(), {timeout: 3000})
    await userEvent.keyboard('/')
    expect(screen.queryByRole('textbox', {name: 'Search photos, tags, places'})).toBeNull()
    await userEvent.keyboard('t')
    await waitFor(() => expect(screen.getByRole('button', {name: /^Share$/})).toBeTruthy())
    const share = screen.getByRole('button', {name: 'Share'})
    for (let i = 0; i < 10 && document.activeElement !== share; i++) await userEvent.keyboard('{Tab}')
    expect(document.activeElement).toBe(share)
    await new Promise(resolve => setTimeout(resolve, 2100))
    expect(screen.getByRole('button', {name: 'Share'})).toBeTruthy()
  })

  const months = [{month: '2019-05', offset: 0}, {month: '2022-08', offset: 700}]
  const offsets: number[] = []
  // A list of 1000 photos over two years, served in the server's pages of 200.
  function longList(dated = true) {
    offsets.length = 0
    const items = (offset: number) => Array.from({length: Math.min(200, 1000 - offset)},
      (_, index) => item({id: `photo-${offset + index}`, width: 600 + (offset + index) ** 2 % 11 * 150}))
    const answer = (offset: number) => ({...searchPage(items(offset), offset, 1000), months: dated ? months : undefined})
    window.__homeGallery = {searchQuery: '', searchPage: answer(0)}
    worker.use(http.get('*/api/search.json', async ({request}) => {
      const offset = Number(new URL(request.url).searchParams.get('offset'))
      offsets.push(offset)
      await delay(150)
      return HttpResponse.json(answer(offset))
    }))
  }
  const slider = () => screen.getByRole('slider', {name: 'Scroll through photos'})
  const value = () => slider().getAttribute('aria-valuetext')
  const shown = () => getComputedStyle(document.querySelector('.quick-scroll')!).opacity
  const atTop = (id: string) => Math.abs(tile(id)!.getBoundingClientRect().top -
    screen.getByLabelText('Photo stream').getBoundingClientRect().top)
  const pointer = (type: 'pointerDown' | 'pointerMove' | 'pointerUp', y: number) =>
    act(() => { fireEvent[type](slider(), {clientY: y, pointerId: 1, pointerType: 'touch', button: 0}) })
  const heightAt = (fraction: number) => {
    const box = slider().getBoundingClientRect()
    return box.top + 22 + fraction * (box.height - 44)
  }

  it.each([[390, 844], [1440, 900]])('shows the slider with month and years while the list moves at %ix%i', async (width, height) => {
    await page.viewport(width, height)
    longList()
    renderGallery('/photos?q=')
    await findTile('photo-0')
    const atRest = width < 768 ? '0' : '1'
    expect(shown()).toBe(atRest)
    expect(screen.queryByRole('button', {name: /Browse dates/})).toBeNull()
    const stream = screen.getByLabelText('Photo stream')
    act(() => { stream.scrollTop = 3000; fireEvent.scroll(stream) })
    await waitFor(() => expect(shown()).toBe('1'))
    expect(value()).toMatch(/^May 2019, \d+ of 1,000$/)
    expect(value()).not.toContain(', 1 of')
    expect([...document.querySelectorAll('.quick-year')].map(year => year.textContent)).toContain('2022')
    const quiet = width < 768 ? 'visible' : 'hidden'
    await waitFor(() => expect([shown(), getComputedStyle(document.querySelector('.quick-label')!).visibility])
      .toEqual([atRest, quiet]), {timeout: 3000})
  })

  it('takes no tap meant for a photo, also right after a drag: only the thumb takes the finger', async () => {
    await page.viewport(390, 844)
    longList()
    renderGallery('/photos?q=')
    await findTile('photo-0')
    const stream = screen.getByLabelText('Photo stream')
    act(() => { stream.scrollTop = 200; fireEvent.scroll(stream) })
    const thumb = document.querySelector('.quick-thumb')!.getBoundingClientRect()
    expect(thumb.width).toBeGreaterThanOrEqual(44)
    expect(thumb.height).toBeGreaterThanOrEqual(44)
    expect(thumb.right).toBe(390)
    const x = thumb.left + 22
    await waitFor(() => expect(document.elementFromPoint(x, thumb.top + 22)!.closest('.quick-thumb')).toBeTruthy())
    const beside = () => document.elementFromPoint(x, heightAt(.5))!.closest('.quick-scroll')
    expect(beside()).toBeNull()
    pointer('pointerDown', heightAt(0))
    pointer('pointerMove', heightAt(.2))
    pointer('pointerUp', heightAt(.2))
    await waitFor(() => expect(value()).toBe('May 2019, 201 of 1,000'))
    await new Promise(resolve => setTimeout(resolve, 900))
    expect(beside()).toBeNull()
    expect(getComputedStyle(document.querySelector('.quick-thumb')!).touchAction).toBe('none')
  })

  it('keeps the list still under a finger that holds the thumb, and drags it from there', async () => {
    await page.viewport(390, 844)
    longList()
    renderGallery('/photos?q=')
    await findTile('photo-0')
    pointer('pointerDown', heightAt(.5))
    pointer('pointerUp', heightAt(.5))
    await waitFor(() => expect(tile('photo-501')).toBeTruthy(), {timeout: 3000})
    const stream = screen.getByLabelText('Photo stream')
    await waitFor(() => expect(screen.queryByText('Loading photos…')).toBeNull())
    const top = stream.scrollTop
    const asked = offsets.length
    const thumb = () => document.querySelector('.quick-thumb')!
    const below = () => {
      const box = thumb().getBoundingClientRect()
      return box.top + box.height / 2 + 18
    }
    const touch = (type: 'pointerDown' | 'pointerMove' | 'pointerUp', y: number) =>
      act(() => { fireEvent[type](thumb(), {clientY: y, pointerId: 1, pointerType: 'touch', button: 0}) })
    const held = below()
    touch('pointerDown', held)
    touch('pointerUp', held)
    await new Promise(resolve => setTimeout(resolve, 300))
    expect([stream.scrollTop, offsets.length, value()]).toEqual([top, asked, 'May 2019, 501 of 1,000'])
    // Moving it by a fifth of the track moves the list by a fifth, wherever the finger holds it.
    const fifth = (slider().getBoundingClientRect().height - 44) / 5
    const from = below()
    touch('pointerDown', from)
    touch('pointerMove', from + fifth)
    expect(value()).toMatch(/, (699|700|701) of 1,000$/)
    touch('pointerUp', from + fifth)
  })

  it('scrolls the list with a wheel over the slider, and names the position of a one month list', async () => {
    await page.viewport(1440, 900)
    longList()
    Object.assign(window.__homeGallery!.searchPage!, {months: months.slice(0, 1)})
    renderGallery('/photos?q=')
    await findTile('photo-0')
    const stream = screen.getByLabelText('Photo stream')
    act(() => { fireEvent.wheel(document.querySelector('.quick-scroll')!, {deltaY: 600}) })
    await waitFor(() => expect(stream.scrollTop).toBe(600))
    await waitFor(() => expect(document.querySelector('.quick-label')!.textContent).not.toBe('1 / 1,000'))
    expect(document.querySelector('.quick-label')!.textContent).toMatch(/^\d+ \/ 1,000$/)
    expect(value()).toMatch(/^\d+ of 1,000$/)
    expect(document.querySelector('.quick-year')).toBeNull()
  })

  it.each([[390, 844], [1440, 900]])('pages down and up the list with the keys, and stays at its very end with End at %ix%i', async (width, height) => {
    await page.viewport(width, height)
    longList()
    renderGallery('/photos?q=')
    await findTile('photo-0')
    act(() => slider().focus())
    await userEvent.keyboard('{PageDown}')
    await waitFor(() => expect(value()).toBe('May 2019, 101 of 1,000'))
    await userEvent.keyboard('{PageUp}')
    await waitFor(() => expect(value()).toBe('May 2019, 1 of 1,000'))
    await userEvent.keyboard('{End}')
    const stream = screen.getByLabelText('Photo stream')
    await waitFor(() => expect(tile('photo-999')!.getBoundingClientRect().bottom)
      .toBeLessThanOrEqual(stream.getBoundingClientRect().bottom + 1), {timeout: 3000})
    // The photos before the last ones load after the jump and must not push the end away.
    await new Promise(resolve => setTimeout(resolve, 600))
    expect(stream.scrollHeight - stream.scrollTop - stream.clientHeight).toBeLessThan(1)
  })

  it.each([[390, 844], [1440, 900]])('has no slider where the whole list fits the screen at %ix%i', async (width, height) => {
    await page.viewport(width, height)
    const answer = searchPage(Array.from({length: 6}, (_, index) => item({id: `photo-${index}`})))
    window.__homeGallery = {searchQuery: '', searchPage: answer}
    worker.use(http.get('*/api/search.json', () => HttpResponse.json(answer)))
    renderGallery('/photos?q=')
    await findTile('photo-0')
    await waitFor(() => expect(screen.queryByRole('slider')).toBeNull())
  })

  it('gives the slider a gutter beside the photos for a mouse', async () => {
    await page.viewport(1440, 900)
    longList()
    renderGallery('/photos?q=')
    await findTile('photo-0')
    const track = slider().getBoundingClientRect()
    await waitFor(() => expect(Math.max(...[...document.querySelectorAll('.tile')]
      .map(tile => tile.getBoundingClientRect().right))).toBeLessThanOrEqual(track.left + 1))
  })

  it('moves the list while dragging, asks little, and lands on the released place', async () => {
    await page.viewport(390, 844)
    longList()
    renderGallery('/photos?q=')
    await findTile('photo-0')
    const started = Date.now()
    pointer('pointerDown', heightAt(0))
    // Empty tiles stand in for photos that are still to come.
    pointer('pointerMove', heightAt(.5))
    expect(document.querySelector('.stream-blank')).toBeTruthy()
    for (let step = 1; step <= 40; step++) {
      pointer('pointerMove', heightAt(step / 50))
      // The label follows the finger without waiting for photos.
      expect(value()).toContain(`, ${(Math.round(step / 50 * 999) + 1).toLocaleString('en')} of 1,000`)
      await new Promise(resolve => setTimeout(resolve, 10))
    }
    expect(value()).toBe('August 2022, 800 of 1,000')
    expect(document.querySelector('.quick-label')!.textContent).toBe('August 2022')
    expect(screen.queryByText('Loading photos…')).toBeNull()
    expect(offsets.length).toBeLessThanOrEqual(Math.ceil((Date.now() - started) / 125) + 1)
    pointer('pointerUp', heightAt(.8))
    await waitFor(() => expect(atTop('photo-799')).toBeLessThanOrEqual(150), {timeout: 3000})
    expect(document.querySelector('.stream-blank')).toBeNull()
    expect(value()).toBe('August 2022, 800 of 1,000')
  })

  it('goes where the track is clicked', async () => {
    await page.viewport(1440, 900)
    longList()
    renderGallery('/photos?q=')
    await findTile('photo-0')
    pointer('pointerDown', heightAt(.5))
    pointer('pointerUp', heightAt(.5))
    await waitFor(() => expect(tile('photo-501')).toBeTruthy(), {timeout: 3000})
    expect(value()).toBe('May 2019, 501 of 1,000')
  })

  it('stays where the finger was when the system takes the touch away', async () => {
    await page.viewport(390, 844)
    longList()
    renderGallery('/photos?q=')
    await findTile('photo-0')
    pointer('pointerDown', heightAt(.5))
    act(() => { fireEvent.pointerCancel(slider(), {pointerId: 1}) })
    expect(value()).toBe('May 2019, 501 of 1,000')
    await waitFor(() => expect(tile('photo-501')).toBeTruthy(), {timeout: 3000})
  })

  it('moves by keys without moving the page, and names the position of a list without dates', async () => {
    await page.viewport(1000, 700)
    longList(false)
    renderGallery('/photos?q=')
    await findTile('photo-0')
    slider().focus()
    await waitFor(() => expect(shown()).toBe('1'))
    const at = async (key: string, expected: string) => {
      await userEvent.keyboard(`{${key}}`)
      await waitFor(() => expect(value()).toBe(expected))
    }
    expect(slider().matches('input[type=range]')).toBe(true)
    await at('End', '1,000 of 1,000')
    await waitFor(() => expect(tile('photo-999')).toBeTruthy(), {timeout: 3000})
    await at('PageUp', '900 of 1,000')
    await at('ArrowDown', '901 of 1,000')
    await at('ArrowUp', '900 of 1,000')
    await at('PageDown', '1,000 of 1,000')
    await at('Home', '1 of 1,000')
    await waitFor(() => expect(atTop('photo-0')).toBeLessThanOrEqual(4), {timeout: 3000})
    expect(screen.getByLabelText('Current URL').textContent).toBe('/photos?q=')
  })
})

describe('part 3 screenshots', () => {
  it.each([[390, 844], [1440, 900]])(
    'captures Home, Photos, the viewer at both scroll states and the slideshow at %s by %s', async (width, height) => {
    await page.viewport(width, height)
    const shoot = (name: string) => {
      expect(document.documentElement.scrollWidth).toBeLessThanOrEqual(width)
      return page.screenshot({path: `.vitest/attachments/reveries-part3-${name}-${width}.png`})
    }
    window.__homeGallery = {}
    const browse = renderGallery('/browse/years')
    await screen.findByRole('link', {name: /Summer/})
    await shoot('home')
    browse.unmount()
    seed()
    const photos = renderGallery('/photos?q=')
    await findTile('photo-0')
    await shoot('photos')
    await userEvent.click(tile('photo-0')!)
    await screen.findByRole('img', {name: 'Trips/Summer image.jpg'})
    await shoot('viewer')
    await userEvent.click(within(screen.getByRole('toolbar', {name: 'Tools'})).getByRole('button', {name: /^Details/}))
    await screen.findByRole('link', {name: 'Sat, 1 June 2024 at 12:00'})
    await waitFor(() => expect(document.querySelector('.viewer')!.hasAttribute('data-details')).toBe(true))
    await shoot('details')
    photos.unmount()
    seed()
    renderGallery('/play?q=')
    await screen.findByRole('main', {name: 'Slideshow'})
    await shoot('slideshow')
  })
})

