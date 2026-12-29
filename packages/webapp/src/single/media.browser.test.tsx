/** Thin items render media while full entries supply details, actions, and downloads. */
import { act, fireEvent, render, screen, waitFor, within } from '@testing-library/react'
import { delay, http, HttpResponse } from 'msw'
import { afterEach, describe, expect, it, vi } from 'vitest'
import { page, userEvent } from 'vitest/browser'
import { imageEntry, item, searchPage } from '../test/fixtures'
import { worker } from '../test/server'
import { findTile, renderGallery, menuAction, tile } from '../test/gallery'
import type { TagEvent } from '../api/models'
import { MediaViewImage } from './MediaViewImage'
import { MediaViewVideo } from './MediaViewVideo'
import { getHigherPreviewUrl, getLowerPreviewUrl } from '../utils/preview'
import { toAbsoluteUrl } from '../utils/toAbsoluteUrl'

function seedViewer() {
  window.__homeGallery = {searchQuery: '',
    searchPage: searchPage([item({id: 'one'}), item({id: 'two'})])}
}

const viewer = () => document.querySelector<HTMLElement>('.viewer')!
const media = () => document.querySelector<HTMLElement>('.viewer-media')!
const scrollTo = (top: number) => act(() => { viewer().scrollTop = top })
const shown = () => viewer().hasAttribute('data-details')
const resized = () => Promise.all(media().getAnimations().map(animation => animation.finished))
const frame = () => new Promise(resolve => requestAnimationFrame(resolve))

describe('media elements', () => {
  afterEach(async () => { await page.viewport(1000, 700) })

  it('RV102: a direct viewer address ignores a stored excluding query', async () => {
    localStorage.setItem('gallery-search', JSON.stringify({state: {search: 'tag:excluded'}}))
    window.__homeGallery = {searchQuery: '', searchPage: searchPage([item({id: 'one'})])}
    renderGallery('/view/one')
    expect(await screen.findByRole('img', {name: 'Trips/Summer image.jpg'})).toBeTruthy()
    expect(screen.getByLabelText('Current URL').textContent).toBe('/view/one')
    expect(screen.queryByRole('alert')).toBeNull()
  })

  /** A link to a photo that is gone or hidden says so once; loading it again cannot help. */
  it('says once that a missing photo is not found, without Retry', async () => {
    window.__homeGallery = {}
    worker.use(http.get('*/api/entry/:id', () => HttpResponse.json(
      {error: {code: 404, message: 'entry not found'}}, {status: 404})),
    http.get('*/api/search.json', () => HttpResponse.json(
      {error: {code: 400, message: 'invalid around id'}}, {status: 400})))
    renderGallery('/view/missing')
    await waitFor(() => expect(screen.getByRole('alert').textContent).toBe('Photo not found.'))
    const alert = await screen.findByRole('alert')
    expect(alert.textContent).toBe('Photo not found.')
    expect(screen.getAllByText('Photo not found.')).toHaveLength(1)
    expect(screen.queryByRole('button', {name: 'Retry'})).toBeNull()
  })

  it('says when a photo cannot load and loads it on Retry', async () => {
    const previews = ['on/e0/none-image-preview-800.jpg']
    const shownPhoto = '.viewer-media img:not([aria-hidden])'
    window.__homeGallery = {searchQuery: '', searchPage: searchPage([item({id: 'one', previews})])}
    renderGallery('/view/one')
    fireEvent.error(document.querySelector(shownPhoto)!)
    expect((await screen.findByRole('alert')).textContent).toContain('The photo did not load.')
    expect(document.querySelector('.viewer-media img')).toBeNull()
    await userEvent.click(screen.getByRole('button', {name: 'Retry'}))
    expect(document.querySelector('.viewer-media img')).toBeTruthy()
  })

  it.each([[[320, 1920], 'works'], [[320, 1920], 'fails'], [[1920], 'fails']] as const)(
    'a photo whose small size fails: sizes %j, the largest %s', async (sizes, largest) => {
      const pixel = await (await fetch('data:image/gif;base64,R0lGODlhAQABAAAAACwAAAAAAQABAAA=')).arrayBuffer()
      worker.use(http.get('*/files/*', async ({request}) => {
        if (request.url.includes('1920') && largest === 'works')
          return HttpResponse.arrayBuffer(pixel, {headers: {'Content-Type': 'image/gif'}})
        await delay(request.url.includes('1920') ? 20 : 80)
        return new HttpResponse(null, {status: 404})
      }))
      const onError = vi.fn()
      render(<div style={{width: 800, height: 600}}><MediaViewImage onError={onError} media={item({id: largest,
        width: 4000, height: 3000, previews: sizes.map(size => `on/e0/${largest}${sizes.length}-image-preview-${size}.jpg`)})} /></div>)
      if (largest === 'fails') return waitFor(() => expect(onError).toHaveBeenCalled())
      await waitFor(() => expect(document.querySelector<HTMLImageElement>('img:not([aria-hidden])')!.src).toContain('1920'))
      expect(onError).not.toHaveBeenCalled()
    })

  it('titles the browser tab with the viewer position', async () => {
    seedViewer()
    renderGallery('/view/one')
    await waitFor(() => expect(document.title).toBe('1 June 2024 · 1 of 2 · Reveries'))
  })

  it('renders thin media with downloadable sources before full files arrive', () => {
    window.__homeGallery = {sources: [{indexName: 'Camera roll', downloadable: true}]}
    const view = render(<MediaViewImage media={item()} showAnnotations={false} zoomFactor={1} onError={() => {}} />)
    expect(screen.getByRole('img', {name: 'Photo'})).toBeTruthy()
    view.unmount()
    const video = imageEntry({type: 'video',
      files: [{index: 'Camera roll', filename: 'Trips/clip.mp4', size: 4096, type: 'video'}],
      previews: ['image-preview-1024.jpg', 'video-preview-720.mp4']})
    const {container} = render(<MediaViewVideo media={video} dispatch={() => {}} />)
    expect(container.querySelector('video')?.getAttribute('aria-label')).toBe('Trips/clip.mp4')
    expect(container.querySelector('video')?.hasAttribute('controls')).toBe(true)
    expect(container.querySelector('source')?.src).toBe(toAbsoluteUrl('files/video-preview-720.mp4'))
  })

  it('requests the original only when zoomed past the previews', async () => {
    const originals: string[] = []
    worker.use(http.get('*/api/sources/*', ({request}) => {
      originals.push(new URL(request.url).pathname)
      return new HttpResponse(null, {status: 404})
    }))
    window.__homeGallery = {sources: [{indexName: 'Camera roll', downloadable: true}]}
    const entry = imageEntry({previews: ['image-preview-320.jpg']})
    const viewer = (zoomFactor: number) => <div style={{width: 1000, height: 700}}>
      <MediaViewImage media={entry} showAnnotations={false} zoomFactor={zoomFactor} onError={() => {}} /></div>
    const view = render(viewer(1))
    await new Promise(resolve => setTimeout(resolve, 200))
    expect(originals).toEqual([])
    view.rerender(viewer(2))
    await waitFor(() => expect(originals).toEqual(['/api/sources/Camera%20roll/Trips/Summer%20image.jpg']))
  })

  it('asks for no original of a zoomed photo in Trash', async () => {
    const originals: string[] = []
    worker.use(http.get('*/api/sources/*', ({request}) => {
      originals.push(new URL(request.url).pathname)
      return new HttpResponse(null, {status: 404})
    }))
    window.__homeGallery = {sources: [{indexName: 'Camera roll', downloadable: true}]}
    render(<div style={{width: 1000, height: 700}}><MediaViewImage zoomFactor={2} showAnnotations={false} onError={() => {}}
      media={imageEntry({previews: ['image-preview-320.jpg'], inTrash: true})} /></div>)
    await new Promise(resolve => setTimeout(resolve, 200))
    expect(originals).toEqual([])
  })

  it('chooses nearest previews independent of server ordering', () => {
    const previews = ['image-preview-128.jpg', 'image-preview-512.jpg', 'image-preview-1920.jpg']
    for (const input of [previews, [...previews].reverse()]) {
      expect(getLowerPreviewUrl(input, 1000)).toBe(toAbsoluteUrl('files/image-preview-512.jpg'))
      expect(getHigherPreviewUrl(input, 500)).toBe(toAbsoluteUrl('files/image-preview-512.jpg'))
      expect(getHigherPreviewUrl(input, 3000)).toBe(toAbsoluteUrl('files/image-preview-1920.jpg'))
    }
  })

  it('renders SFace without fabricated ages and uses server-ready tag links', async () => {
    seedViewer()
    worker.use(http.get('*/api/entry/:id', () => HttpResponse.json(imageEntry({id: 'one', faces: [
      {gender: 'unknown', age: 0, descriptorModel: 'opencv/face_recognition_sface@revision'},
      {gender: 'female', age: 22.3, descriptorModel: 'face-api'},
    ], tagQueries: [{name: 'summer trip', query: 'tag:"summer trip"'}, {name: 'unrepresentable', error: 'cannot quote tag'}]}))))
    renderGallery('/view/one')
    await menuAction(/^Details/)
    expect(screen.queryByText('Face')).toBeNull()
    expect(screen.queryByText('female (~22y)')).toBeNull()
    expect(screen.queryByText(/Faces and objects/)).toBeNull()
    expect(screen.queryByText(/unknown|~0y/)).toBeNull()
    expect(screen.getByRole('alert').textContent).toContain('cannot quote tag')
    await userEvent.click(screen.getByRole('button', {name: 'summer trip'}))
    await waitFor(() => expect(screen.getByLabelText('Current URL').textContent)
      .toBe('/photos?q=tag%3A%22summer+trip%22'))
  })

  it('RV126: the viewer removes a tag from its current photo only', async () => {
    seedViewer()
    let saved: unknown
    worker.use(http.post('*/api/events', async ({request}) => {
      saved = await request.json()
      return new HttpResponse(null, {status: 204})
    }))
    renderGallery('/view/one')
    await menuAction('Edit tags')
    await userEvent.click(await screen.findByRole('button', {name: 'Remove tag summer'}))
    await waitFor(() => expect(saved).toMatchObject({targetIds: ['one'], actions: [{action: 'removeTag', value: 'summer'}]}))
  })

  it('names the tags of a photo as people say them', async () => {
    seedViewer()
    worker.use(http.get('*/api/entry/:id', () => HttpResponse.json(imageEntry({id: 'one',
      tagQueries: [{name: 'journey/trip/Paris January 2023', query: 'x'}, {name: '@babi/Zahrada', query: 'y'}]}))))
    renderGallery('/view/one')
    const details = within(await screen.findByRole('region', {name: 'Details'}))
    expect(await details.findByRole('button', {name: 'Paris January 2023'})).toBeTruthy()
    expect(details.getByRole('button', {name: 'Zahrada · babi'})).toBeTruthy()
  })

  it('offers Retry when the photo details fail to load', async () => {
    seedViewer()
    let calls = 0
    worker.use(http.get('*/api/entry/:id', () => ++calls === 1
      ? HttpResponse.error()
      : HttpResponse.json(imageEntry({id: 'one'}))))
    renderGallery('/view/one')
    await userEvent.click(await screen.findByRole('button', {name: 'Retry'}))
    await waitFor(() => expect(screen.queryByRole('alert')).toBeNull())
    await menuAction('Edit tags')
    expect((await screen.findByRole('combobox', {name: 'Add tag'}) as HTMLInputElement).disabled).toBe(false)
  })

  it('shows the api error message when a tag change is refused', async () => {
    seedViewer()
    worker.use(http.post('*/api/events', () => HttpResponse.json(
      {error: {code: 400, message: 'tag must not be empty'}}, {status: 400})))
    renderGallery('/view/one')
    await menuAction('Edit tags')
    await userEvent.click(await screen.findByRole('button', {name: 'Remove tag summer'}))
    expect((await screen.findByRole('alert')).textContent).toBe('tag must not be empty')
  })

  it('RV168: shows zero latitude and longitude with a map action', async () => {
    seedViewer()
    renderGallery('/view/one')
    await menuAction(/^Details/)
    const button = await screen.findByRole('button', {name: 'Show on map'})
    await userEvent.click(button)
    await waitFor(() => expect(screen.getByLabelText('Current URL').textContent)
      .toContain('/map?lat=0&lng=0&zoom=14'))
  })

  it('RV103: typing in the tag input keeps the photo and a closed panel keeps the keys', async () => {
    seedViewer()
    renderGallery('/view/one')
    await menuAction('Edit tags')
    const input = await screen.findByRole('combobox', {name: 'Add tag'})
    await userEvent.fill(input, 'jks')
    await userEvent.keyboard('{ArrowRight}')
    expect(screen.getByLabelText('Current URL').textContent).toBe('/view/one')
    await userEvent.click(screen.getByRole('button', {name: 'Done'}))
    await userEvent.keyboard('{ArrowRight}')
    await waitFor(() => expect(screen.getByLabelText('Current URL').textContent).toBe('/view/two'))
  })

  it('steps with the arrow keys beside Details and returns to the photo before leaving', async () => {
    window.__homeGallery = {searchQuery: '',
      searchPage: searchPage([item({id: 'one'}), item({id: 'two'}), item({id: 'three'})])}
    renderGallery('/photos?q=')
    await userEvent.click(await findTile('one'))
    await menuAction(/^Details/)
    await waitFor(() => expect(document.querySelector('.viewer')!.hasAttribute('data-details')).toBe(true))
    ;(document.activeElement as HTMLElement)?.blur()
    await userEvent.keyboard('{ArrowRight}')
    await waitFor(() => expect(screen.getByLabelText('Current URL').textContent).toBe('/view/two'))
    expect(document.querySelector('.viewer')!.hasAttribute('data-details')).toBe(true)
    act(() => { document.body.dispatchEvent(new KeyboardEvent('keydown', {key: 'Escape', bubbles: true})) })
    await waitFor(() => expect(document.querySelector('.viewer')!.hasAttribute('data-details')).toBe(false))
    expect(document.querySelector('.viewer')!.scrollTop).toBe(0)
    await userEvent.keyboard('{ArrowRight}')
    await waitFor(() => expect(screen.getByLabelText('Current URL').textContent).toBe('/view/three'))
    await userEvent.keyboard('{Escape}')
    await waitFor(() => expect(screen.getByLabelText('Current URL').textContent).toBe('/photos?q='))
  })

  it('focuses Add tag on a desktop viewport and leaves it unfocused on a phone', async () => {
    seedViewer()
    const viewer = renderGallery('/view/one')
    await menuAction('Edit tags')
    await waitFor(() => expect(document.activeElement).toBe(screen.getByRole('combobox', {name: 'Add tag'})))
    await userEvent.click(screen.getByRole('button', {name: 'Done'}))
    viewer.unmount()
    await page.viewport(390, 844)
    renderGallery('/view/one')
    await menuAction('Edit tags')
    expect(document.activeElement).not.toBe(await screen.findByRole('combobox', {name: 'Add tag'}))
  })

  it('returns to the last viewed photo after stepping in the viewer', async () => {
    const photos = searchPage(['one', 'two', 'three', 'four', 'five'].map(id => item({id})))
    window.__homeGallery = {searchQuery: '', searchPage: photos}
    worker.use(http.get('*/api/search.json', () => HttpResponse.json(photos)))
    renderGallery('/photos?q=')
    await userEvent.click(await findTile('one'))
    await screen.findByRole('img', {name: 'Trips/Summer image.jpg'})
    ;(document.activeElement as HTMLElement)?.blur()
    await userEvent.keyboard('{ArrowRight}')
    await waitFor(() => expect(screen.getByLabelText('Current URL').textContent).toBe('/view/two'))
    await userEvent.keyboard('{ArrowRight}')
    await waitFor(() => expect(screen.getByLabelText('Current URL').textContent).toBe('/view/three'))
    await userEvent.keyboard('{Escape}')
    await waitFor(() => expect(screen.getByLabelText('Current URL').textContent).toBe('/photos?q='))
    await waitFor(() => expect(document.activeElement).toBe(tile('three')))
  })

  it('refreshes the viewer around its ID when earlier photos disappear', async () => {
    class Source {
      static current: Source
      onmessage: ((event: {data: string}) => void) | null = null
      constructor() { Source.current = this }
      close() {}
    }
    vi.stubGlobal('EventSource', Source)
    window.__homeGallery = {searchQuery: '', searchPage: searchPage(
      Array.from({length: 200}, (_, index) => item({id: `photo-${200 + index}`})), 200, 500)}
    const requests: URL[] = []
    worker.use(http.get('*/api/search.json', ({request}) => {
      const url = new URL(request.url)
      requests.push(url)
      const offset = url.searchParams.has('around') ? 200 : Number(url.searchParams.get('offset'))
      return HttpResponse.json(searchPage(Array.from({length: 200}, (_, index) =>
        item({id: `photo-${offset + index + 2}`})), offset, 498))
    }))
    renderGallery('/view/photo-300')
    await screen.findByRole('img', {name: 'Trips/Summer image.jpg'})
    act(() => Source.current.onmessage!({data: JSON.stringify({type: 'server', action: 'databaseReloaded'})}))
    await waitFor(() => expect(requests).toHaveLength(1))
    expect(requests[0].searchParams.get('around')).toBe('photo-300')
    await userEvent.click(screen.getByRole('button', {name: 'Next photo'}))
    await waitFor(() => expect(screen.getByLabelText('Current URL').textContent).toBe('/view/photo-301'))
  })

  it('overlays the bar so hiding it does not move the photo', async () => {
    seedViewer()
    renderGallery('/view/one')
    const photo = await screen.findByRole('img', {name: 'Trips/Summer image.jpg'})
    const shown = photo.getBoundingClientRect()
    expect(document.querySelector('.viewer-media')!.getBoundingClientRect().top).toBe(0)
    await userEvent.keyboard('t')
    await waitFor(() => expect(document.querySelector('.gallery-bar.chrome-hidden')).toBeTruthy())
    expect(photo.getBoundingClientRect().toJSON()).toEqual(shown.toJSON())
  })

  it('shows the date and the position in the query', async () => {
    window.__homeGallery = {searchQuery: '',
      searchPage: searchPage([item({id: 'one'}), item({id: 'two'})], 0, 1500)}
    renderGallery('/view/one')
    expect(await screen.findByText('1 June 2024 · 1 of 1,500')).toBeTruthy()
    await userEvent.click(screen.getByRole('button', {name: 'Next photo'}))
    expect(await screen.findByText('1 June 2024 · 2 of 1,500')).toBeTruthy()
  })

  it('shows a malformed date as written in the bar and in Details', async () => {
    window.__homeGallery = {searchQuery: '',
      searchPage: searchPage([item({id: 'one', date: 'not-a-date'})])}
    worker.use(http.get('*/api/entry/:id', () => HttpResponse.json(imageEntry({id: 'one', date: 'not-a-date'}))))
    renderGallery('/view/one')
    expect(await screen.findByText('not-a-date · 1 of 1')).toBeTruthy()
    await menuAction(/^Details/)
    expect(await screen.findByRole('link', {name: 'not-a-date'})).toBeTruthy()
  })

  it('Details shows the date as text when the entry has no day query', async () => {
    seedViewer()
    worker.use(http.get('*/api/entry/:id', () => HttpResponse.json(imageEntry({id: 'one', dayQuery: undefined}))))
    renderGallery('/view/one')
    await menuAction(/^Details/)
    expect(await screen.findByText('Sat, 1 June 2024 at 12:00')).toBeTruthy()
    expect(screen.queryByRole('link', {name: 'Sat, 1 June 2024 at 12:00'})).toBeNull()
  })

  /** Comments list under Details; Save posts one comment event and a failure keeps the text. */
  it('Details lists comments, saves a comment and removes one of the user\'s own', async () => {
    seedViewer()
    const comments = [
      {id: 'c1', name: 'Ana', date: '2024-06-02T10:00:00.000Z', text: 'the cake', own: true},
      {id: 'c2', date: '2024-06-03T10:00:00.000Z', text: 'nice', own: false}]
    worker.use(http.get('*/api/entry/:id', () => HttpResponse.json(imageEntry({id: 'one', comments}))))
    const events: TagEvent[] = []
    let status = 500
    worker.use(http.post('*/api/events', async ({request}) => {
      events.push(await request.json() as TagEvent)
      return status === 201 ? new HttpResponse(null, {status}) : HttpResponse.json({error: {message: 'Disk full'}}, {status})
    }))
    renderGallery('/view/one')
    await menuAction('Details, 2 comments')
    const section = await screen.findByRole('region', {name: 'Comments'})
    expect(within(section).getAllByRole('article').map(row => row.textContent)).toEqual(
      ['niceGuest · 3 June 2024', 'the cakeAna · 2 June 2024Delete'])
    expect(screen.queryByRole('button', {name: 'Post'})).toBeNull()
    const confirm = vi.spyOn(window, 'confirm').mockReturnValue(false)
    await userEvent.fill(screen.getByRole('textbox', {name: 'Add a comment'}), 'Grandpa\'s cake')
    await userEvent.click(screen.getByRole('button', {name: 'Post'}))
    expect((await screen.findByRole('alert')).textContent).toBe('Disk full')
    expect((screen.getByRole('textbox', {name: 'Add a comment'}) as HTMLTextAreaElement).value).toBe('Grandpa\'s cake')
    status = 201
    await userEvent.click(screen.getByRole('button', {name: 'Post'}))
    await waitFor(() => expect((screen.getByRole('textbox', {name: 'Add a comment'}) as HTMLInputElement).value).toBe(''))
    expect(events.map(event => event.actions)).toEqual([
      [{action: 'comment', value: 'Grandpa\'s cake'}], [{action: 'comment', value: 'Grandpa\'s cake'}]])
    expect(document.activeElement).toBe(section)
    await userEvent.click(screen.getByRole('button', {name: 'Delete'}))
    expect(confirm).toHaveBeenCalledWith('Delete this comment?')
    expect(events).toHaveLength(2)
    confirm.mockReturnValue(true)
    await userEvent.click(screen.getByRole('button', {name: 'Delete'}))
    await waitFor(() => expect(events).toHaveLength(3))
    expect(events[2].actions).toEqual([{action: 'removeComment', value: 'c1'}])
  })

  /** A live refresh keeps the comment draft; a pending Save shows Saving… and posts once. */
  it('keeps a comment draft over a live refresh and saves once', async () => {
    class Source {
      static current: Source
      onmessage: ((event: {data: string}) => void) | null = null
      constructor() { Source.current = this }
      close() {}
    }
    vi.stubGlobal('EventSource', Source)
    window.__homeGallery = {searchQuery: '', searchPage: searchPage([item({id: 'one'}), item({id: 'two'})])}
    let entries = 0
    const events: TagEvent[] = []
    worker.use(
      http.get('*/api/entry/:id', () => { entries++; return HttpResponse.json(imageEntry({id: 'one'})) }),
      http.post('*/api/events', async ({request}) => {
        events.push(await request.json() as TagEvent)
        await delay(200)
        return new HttpResponse(null, {status: 201})
      }))
    renderGallery('/view/one')
    await menuAction(/^Details/)
    const field = await screen.findByRole('textbox', {name: 'Add a comment'})
    await userEvent.fill(field, 'my draft')
    const before = entries
    act(() => Source.current.onmessage!({data: JSON.stringify({type: 'server', action: 'databaseReloaded'})}))
    await waitFor(() => expect(entries).toBeGreaterThan(before))
    expect((screen.getByRole('textbox', {name: 'Add a comment'}) as HTMLInputElement).value).toBe('my draft')
    await userEvent.click(screen.getByRole('button', {name: 'Post'}))
    const saving = await screen.findByRole('button', {name: 'Posting…'})
    expect((saving as HTMLButtonElement).disabled).toBe(true)
    expect((screen.getByRole('textbox', {name: 'Add a comment'}) as HTMLInputElement).readOnly).toBe(true)
    await waitFor(() => expect(screen.queryByRole('button', {name: 'Posting…'})).toBeNull())
    expect((screen.getByRole('textbox', {name: 'Add a comment'}) as HTMLInputElement).readOnly).toBe(false)
    expect(events).toHaveLength(1)
  })

  /** A refresh answered with access denied drops the cached full entry. */
  it('drops the cached entry when its refresh is refused', async () => {
    class Source {
      static current: Source
      onmessage: ((event: {data: string}) => void) | null = null
      constructor() { Source.current = this }
      close() {}
    }
    vi.stubGlobal('EventSource', Source)
    window.__homeGallery = {searchQuery: '', searchPage: searchPage([item({id: 'one'}), item({id: 'two'})])}
    let status = 200
    let entries = 0
    worker.use(http.get('*/api/entry/:id', () => {
      entries++
      return status === 200 ? HttpResponse.json(imageEntry({id: 'one'}))
        : HttpResponse.json({error: {message: 'Entry not found'}}, {status})
    }))
    renderGallery('/view/one')
    await userEvent.click(await screen.findByRole('button', {name: 'Edit tags'}))
    await waitFor(() => expect((screen.getByRole('combobox', {name: 'Add tag'}) as HTMLInputElement).disabled).toBe(false))
    status = 404
    act(() => Source.current.onmessage!({data: JSON.stringify({type: 'server', action: 'databaseReloaded'})}))
    await waitFor(() => expect(entries).toBeGreaterThan(1))
    await waitFor(() => expect((screen.getByRole('combobox', {name: 'Add tag'}) as HTMLInputElement).disabled).toBe(true))
  })

  /** A draft belongs to its photo and outlives a visit to the next one. */
  it('keeps an unsent comment while the reader looks at the next photo', async () => {
    window.__homeGallery = {searchQuery: '', searchPage: searchPage([item({id: 'one'}), item({id: 'two'})])}
    worker.use(http.get('*/api/entry/:id', ({params}) => HttpResponse.json(imageEntry({id: String(params.id)}))))
    renderGallery('/view/one')
    const field = () => screen.getByRole<HTMLTextAreaElement>('textbox', {name: 'Add a comment'})
    await userEvent.fill(await screen.findByRole('textbox', {name: 'Add a comment'}), 'half a thought')
    await userEvent.click(screen.getByRole('button', {name: 'Next photo'}))
    await waitFor(() => expect(field().value).toBe(''))
    await userEvent.click(screen.getByRole('button', {name: 'Previous photo'}))
    await waitFor(() => expect(field().value).toBe('half a thought'))
    await userEvent.fill(field(), '')
  })

  it('says that the session ended instead of showing the sign-in page source', async () => {
    seedViewer()
    worker.use(http.post('*/api/events', () => new HttpResponse('<!doctype html><title>Sign in</title>', {status: 401})))
    renderGallery('/view/one')
    await userEvent.fill(await screen.findByRole('textbox', {name: 'Add a comment'}), 'hello')
    await userEvent.click(screen.getByRole('button', {name: 'Post'}))
    expect((await screen.findByRole('alert')).textContent).toBe('You are signed out. Sign in from another tab, then try again.')
    await userEvent.fill(screen.getByRole('textbox', {name: 'Add a comment'}), '')
  })

  it('counts the comments on the Details tool, and i still opens Details', async () => {
    seedViewer()
    worker.use(http.get('*/api/entry/:id', () => HttpResponse.json(imageEntry({id: 'one', comments: [
      {id: 'c1', name: 'Ana', date: '2024-06-02T10:00:00.000Z', text: 'the cake', own: false}]}))))
    renderGallery('/view/one')
    expect((await screen.findByRole('button', {name: 'Details, 1 comment'})).textContent).toBe('1 comment')
    ;(document.activeElement as HTMLElement)?.blur()
    await userEvent.keyboard('i')
    await waitFor(() => expect(viewer().hasAttribute('data-details')).toBe(true))
  })

  /** Focus that enters Details ends below the photo once the photo has shrunk. */
  it('keeps a focused Details control clear of the photo after the photo shrinks', async () => {
    await page.viewport(1280, 800)
    seedViewer()
    renderGallery('/view/one')
    const link = await screen.findByRole('link', {name: 'Sat, 1 June 2024 at 12:00'})
    link.focus()
    await waitFor(() => expect(viewer().hasAttribute('data-details')).toBe(true))
    await waitFor(() => expect(media().getBoundingClientRect().height).toBeCloseTo(360, 0), {timeout: 2000})
    await waitFor(() => expect(link.getBoundingClientRect().top)
      .toBeGreaterThanOrEqual(media().getBoundingClientRect().bottom))
  })

  it('Details shows a recorded place', async () => {
    seedViewer()
    worker.use(http.get('*/api/entry/:id', () => HttpResponse.json(imageEntry({id: 'one', city: 'Brno'}))))
    renderGallery('/view/one')
    await menuAction(/^Details/)
    expect(await screen.findByText('Brno')).toBeTruthy()
  })

  it('Details links the date and names the file with its size', async () => {
    seedViewer()
    worker.use(http.get('*/api/entry/:id', () => HttpResponse.json(imageEntry({id: 'one',
      files: [{index: 'Camera roll', filename: 'Trips/Summer image.jpg', size: 468787, type: 'image'}]}))))
    renderGallery('/view/one')
    await menuAction(/^Details/)
    const day = await screen.findByRole('link', {name: 'Sat, 1 June 2024 at 12:00'})
    expect(screen.getByText('Summer image.jpg · 457.8 KB').getAttribute('title')).toBe('Trips/Summer image.jpg')
    await userEvent.click(day)
    await waitFor(() => expect(screen.getByLabelText('Current URL').textContent)
      .toBe('/photos?q=year%3A2024+month%3A06+day%3A01'))
  })

  it('moves to the next photo while Edit tags is open', async () => {
    seedViewer()
    renderGallery('/view/one')
    await menuAction('Edit tags')
    await userEvent.click(screen.getByRole('button', {name: 'Next photo'}))
    await waitFor(() => expect(screen.getByLabelText('Current URL').textContent).toBe('/view/two'))
    expect(screen.getByRole('complementary')).toBeTruthy()
  })

  it('keyboard activation on the next control uses the page order', async () => {
    seedViewer()
    renderGallery('/view/one')
    screen.getByRole('button', {name: 'Next photo'}).focus()
    await userEvent.keyboard('{Enter}')
    await waitFor(() => expect(screen.getByLabelText('Current URL').textContent).toBe('/view/two'))
  })

  it.each(['Photos', 'Back'])('closes Edit tags when leaving the viewer with %s', async name => {
    seedViewer()
    const {router} = renderGallery('/photos?q=')
    await userEvent.click(await findTile('one'))
    await menuAction('Edit tags')
    await screen.findByRole('complementary', {name: 'Edit tags panel'})
    if (name === 'Photos') await userEvent.click(screen.getByRole('button', {name}))
    else await act(() => router.navigate(-1))
    await waitFor(() => expect(screen.getByLabelText('Current URL').textContent).toBe(name === 'Photos' ? '/photos' : '/photos?q='))
    expect(screen.queryByRole('complementary', {name: 'Edit tags panel'})).toBeNull()
  })

  it('keeps the viewer keys after clicking an arrow', async () => {
    window.__homeGallery = {searchQuery: '',
      searchPage: searchPage([item({id: 'one'}), item({id: 'two'}), item({id: 'three'})])}
    renderGallery('/photos?q=')
    await userEvent.click(await findTile('one'))
    await userEvent.click(await screen.findByRole('button', {name: 'Next photo'}))
    await waitFor(() => expect(screen.getByLabelText('Current URL').textContent).toBe('/view/two'))
    await userEvent.keyboard('{ArrowRight}')
    await waitFor(() => expect(screen.getByLabelText('Current URL').textContent).toBe('/view/three'))
    await userEvent.keyboard('{Escape}')
    await waitFor(() => expect(screen.getByLabelText('Current URL').textContent).toBe('/photos?q='))
  })

  /** Swipe up scrolls to Details; successive downward swipes return to the photo and then the list. */
  it('scrolls to Details on a swipe up and back to the photo, then the list, on swipe down', async () => {
    window.__homeGallery = {searchQuery: '',
      searchPage: searchPage([item({id: 'one'}), item({id: 'two'}), item({id: 'three'})])}
    renderGallery('/photos?q=')
    await userEvent.click(await findTile('one'))
    await screen.findByRole('img', {name: 'Trips/Summer image.jpg'})
    vi.spyOn(Element.prototype, 'setPointerCapture').mockImplementation(() => {})
    const node = document.querySelector<HTMLElement>('.zoomable')!
    const swipe = (from: number, to: number) => act(() => {
      fireEvent.pointerDown(node, {pointerId: 1, pointerType: 'touch', clientX: 200, clientY: from})
      fireEvent.pointerUp(node, {pointerId: 1, pointerType: 'touch', clientX: 200, clientY: to})
    })
    swipe(500, 300)
    await waitFor(() => expect(viewer().hasAttribute('data-details')).toBe(true))
    await resized()
    expect(viewer().scrollTop).toBe(96)
    await userEvent.wheel(node, {delta: {y: 100}})
    await userEvent.wheel(node, {delta: {y: 100}})
    expect(viewer().hasAttribute('data-details')).toBe(true)
    swipe(300, 500)
    await waitFor(() => expect(viewer().hasAttribute('data-details')).toBe(false))
    expect(viewer().scrollTop).toBe(0)
    expect(screen.getByLabelText('Current URL').textContent).toBe('/view/one')
    swipe(300, 500)
    await waitFor(() => expect(screen.getByLabelText('Current URL').textContent).toBe('/photos?q='))
    await userEvent.click(await findTile('one'))
    await screen.findByRole('img', {name: 'Trips/Summer image.jpg'})
    await userEvent.wheel(document.querySelector('.zoomable')!, {delta: {y: 200}})
    await waitFor(() => expect(viewer().hasAttribute('data-details')).toBe(true))
    await userEvent.click(screen.getByRole('button', {name: 'Edit tags'}))
    await userEvent.wheel(document.querySelector('.zoomable')!, {delta: {y: 100}})
    expect(screen.getByRole('complementary', {name: 'Edit tags panel'})).toBeTruthy()
  })

  it('presses the focused arrow once on Space', async () => {
    window.__homeGallery = {searchQuery: '',
      searchPage: searchPage([item({id: 'one'}), item({id: 'two'}), item({id: 'three'})])}
    renderGallery('/view/one')
    screen.getByRole('button', {name: 'Next photo'}).focus()
    await userEvent.keyboard(' ')
    await waitFor(() => expect(screen.getByLabelText('Current URL').textContent).toBe('/view/two'))
    expect(screen.getByLabelText('Current URL').textContent).not.toBe('/view/three')
  })

  it('keeps prefix-relative API, preview, download, and share URLs', async () => {
    const base = document.createElement('base')
    base.dataset.testBase = ''
    base.href = `${location.origin}/reveries/`
    document.head.append(base)
    seedViewer()
    window.__homeGallery!.sources = [{indexName: 'Camera roll', downloadable: true}]
    renderGallery('/view/one')
    await screen.findByRole('img', {name: 'Trips/Summer image.jpg'})
    const link = await screen.findByRole('link', {name: 'Download'})
    expect(link.getAttribute('href')).toBe(`${location.origin}/reveries/api/sources/Camera%20roll/Trips/Summer%20image.jpg`)
    expect(getHigherPreviewUrl(item().previews, 100)).toBe(`${location.origin}/reveries/files/image-preview-128.jpg`)
    expect(toAbsoluteUrl('view/one')).toBe(`${location.origin}/reveries/view/one`)
  })
})

describe('viewer details column', () => {
  afterEach(async () => { await page.viewport(1000, 700) })

  const sizes = [[390, 844], [1440, 900]]
  const place = () => worker.use(http.get('*/api/entry/:id', () =>
    HttpResponse.json(imageEntry({id: 'one', city: 'Lisbon', country: 'Portugal'}))))
  const animate = () => localStorage.setItem('gallery-single-view', JSON.stringify({state: {reduceMotion: false}}))

  it.each(sizes)('fills the screen with the photo and hides Details at %s by %s', async (width, height) => {
    await page.viewport(width, height)
    seedViewer()
    place()
    renderGallery('/view/one')
    const region = await screen.findByRole('region', {name: 'Details'})
    const box = media().getBoundingClientRect()
    expect([box.top, box.height, box.width]).toEqual([0, innerHeight, innerWidth])
    expect(region.getBoundingClientRect().top).toBeGreaterThanOrEqual(innerHeight)
    expect(shown()).toBe(false)
  })

  it.each(sizes)('shrinks the photo to 45 percent at 65 px and restores it at 0 at %s by %s', async (width, height) => {
    await page.viewport(width, height)
    animate()
    seedViewer()
    place()
    renderGallery('/view/one')
    const region = await screen.findByRole('region', {name: 'Details'})
    await screen.findByText('Lisbon, Portugal')
    const style = getComputedStyle(media())
    expect(style.transitionProperty).toContain('height')
    expect(style.transitionDuration.split(', ')).toContain('0.2s')
    scrollTo(65)
    await waitFor(() => expect(shown()).toBe(true))
    await waitFor(() => expect(Math.abs(media().getBoundingClientRect().height - .45 * innerHeight)).toBeLessThan(1))
    expect(viewer().scrollTop).toBe(65)
    const bottom = media().getBoundingClientRect().bottom
    for (const node of [screen.getByRole('link', {name: 'Sat, 1 June 2024 at 12:00'}),
      screen.getByText('Lisbon, Portugal'), within(region).getByText('summer')]) {
      const box = node.getBoundingClientRect()
      expect(box.top).toBeGreaterThanOrEqual(bottom)
      expect(box.bottom).toBeLessThanOrEqual(innerHeight)
    }
    scrollTo(0)
    await waitFor(() => expect(shown()).toBe(false))
    await waitFor(() => expect(media().getBoundingClientRect().height).toBe(innerHeight))
  })

  it('keeps a sparse photo at 45 percent across the threshold', async () => {
    animate()
    seedViewer()
    worker.use(http.get('*/api/entry/:id', () => HttpResponse.json(imageEntry({id: 'one', files: undefined,
      tags: [], tagQueries: [], latitude: undefined, longitude: undefined}))))
    renderGallery('/view/one')
    const region = await screen.findByRole('region', {name: 'Details'})
    await waitFor(() => expect(screen.getByRole('link', {name: 'Sat, 1 June 2024 at 12:00'})).toBeTruthy())
    expect(region.offsetHeight).toBeGreaterThanOrEqual(viewer().clientHeight)
    scrollTo(65)
    await waitFor(() => expect(shown()).toBe(true))
    const end = performance.now() + 500
    while (performance.now() < end) {
      await frame()
      expect(shown()).toBe(true)
      expect(viewer().scrollTop).toBe(65)
    }
  })

  it('scrolls to Details on i and the Details tool and leaves with the second Escape', async () => {
    seedViewer()
    place()
    renderGallery('/photos?q=')
    await userEvent.click(await findTile('one'))
    const comments = await screen.findByRole('region', {name: 'Comments'})
    ;(document.activeElement as HTMLElement)?.blur()
    await userEvent.keyboard('i')
    await waitFor(() => expect(shown()).toBe(true))
    expect(viewer().scrollTop).toBe(96)
    expect(Math.abs(comments.getBoundingClientRect().top - media().getBoundingClientRect().bottom)).toBeLessThanOrEqual(1)
    await userEvent.keyboard('{Escape}')
    await waitFor(() => expect(viewer().scrollTop).toBe(0))
    expect(screen.getByLabelText('Current URL').textContent).toBe('/view/one')
    await menuAction(/^Details/)
    await waitFor(() => expect(viewer().scrollTop).toBe(96))
    expect(screen.queryByRole('complementary')).toBeNull()
    await userEvent.keyboard('{Escape}')
    await waitFor(() => expect(shown()).toBe(false))
    await userEvent.keyboard('{Escape}')
    await waitFor(() => expect(screen.getByLabelText('Current URL').textContent).toBe('/photos?q='))
  })

  it('pans a zoomed photo without scrolling the viewer and scrolls it at fit', async () => {
    seedViewer()
    renderGallery('/view/one')
    const zoomable = await vi.waitFor(() => {
      const node = document.querySelector<HTMLElement>('.zoomable')
      if (!node) throw new Error('No photo')
      return node
    })
    vi.spyOn(Element.prototype, 'setPointerCapture').mockImplementation(() => {})
    const image = zoomable.querySelector<HTMLElement>('.zoomable-image')!
    await userEvent.dblClick(zoomable)
    expect(viewer().hasAttribute('data-zoomed')).toBe(true)
    const before = image.style.transform
    act(() => {
      fireEvent.pointerDown(zoomable, {pointerId: 1, clientX: 200, clientY: 300})
      fireEvent.pointerMove(zoomable, {pointerId: 1, clientX: 150, clientY: 280})
      fireEvent.pointerUp(zoomable, {pointerId: 1, clientX: 150, clientY: 280})
    })
    expect(image.style.transform).not.toBe(before)
    expect(viewer().scrollTop).toBe(0)
    const zoomed = image.style.transform
    await userEvent.wheel(zoomable, {delta: {y: 100}})
    expect(viewer().scrollTop).toBe(0)
    await waitFor(() => expect(image.style.transform).not.toBe(zoomed))
    await userEvent.dblClick(zoomable)
    expect(viewer().hasAttribute('data-zoomed')).toBe(false)
    await userEvent.wheel(zoomable, {delta: {y: 100}})
    await expect.poll(() => viewer().scrollTop).toBeGreaterThan(0)
  })

  it('keeps the scroll position on Next and Previous', async () => {
    seedViewer()
    renderGallery('/view/one')
    await menuAction(/^Details/)
    await waitFor(() => expect(viewer().scrollTop).toBe(96))
    await resized()
    await userEvent.click(screen.getByRole('button', {name: 'Next photo'}))
    await waitFor(() => expect(screen.getByLabelText('Current URL').textContent).toBe('/view/two'))
    expect(viewer().scrollTop).toBe(96)
    expect(shown()).toBe(true)
    await screen.findByRole('link', {name: 'Sat, 1 June 2024 at 12:00'})
    expect(viewer().scrollTop).toBe(96)
    await userEvent.click(screen.getByRole('button', {name: 'Previous photo'}))
    await waitFor(() => expect(screen.getByLabelText('Current URL').textContent).toBe('/view/one'))
    expect(viewer().scrollTop).toBe(96)
  })

  it('resizes the photo at once with Animations off', async () => {
    localStorage.setItem('gallery-single-view', JSON.stringify({state: {reduceMotion: true}}))
    seedViewer()
    renderGallery('/view/one')
    await screen.findByRole('region', {name: 'Details'})
    expect(getComputedStyle(media()).transitionDuration).toBe('0s')
    scrollTo(65)
    await waitFor(() => expect(shown()).toBe(true))
    await frame()
    await frame()
    expect(media().getBoundingClientRect().height).toBeCloseTo(.45 * innerHeight, 0)
  })
})

it('opens the person of a face that belongs to one and searches any other face', async () => {
  localStorage.setItem('gallery-single-view', JSON.stringify({state: {debugAnnotations: true}, version: 1}))
  seedViewer()
  worker.use(http.get('*/api/entry/:id', () => HttpResponse.json(imageEntry({id: 'one',
    faces: [{descriptorModel: 'face-api'}, {descriptorModel: 'face-api'}], personFaces: [1]}))))
  renderGallery('/view/one')
  await menuAction(/^Details/)
  await screen.findByRole('button', {name: 'Find photos with this face'})
  await userEvent.click(screen.getByRole('button', {name: 'Open this person'}))
  await waitFor(() => expect(new URL(screen.getByLabelText('Current URL').textContent!, location.href)
    .searchParams.get('q')).toBe('face:one.1'))
  localStorage.removeItem('gallery-single-view')
})
