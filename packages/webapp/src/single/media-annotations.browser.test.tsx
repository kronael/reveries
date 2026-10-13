/** A large preview can load first without invalid annotation geometry. */
import { render, waitFor } from '@testing-library/react'
import { HttpResponse, delay, http } from 'msw'
import { MemoryRouter } from 'react-router-dom'
import { describe, expect, it } from 'vitest'
import { imageEntry } from '../test/fixtures'
import { worker } from '../test/server'
import { MediaViewImage } from './MediaViewImage'
import { AppContextProvider } from '../AppContext'

const PNG = Uint8Array.from(atob('iVBORw0KGgoAAAANSUhEUgAAAB4AAAAUCAIAAAAVyRqTAAAAHUlEQVR4nGNooBlgGDV61OhRo0eNHjV61OihaDQA+o2ELgHZadsAAAAASUVORK5CYII='), c => c.charCodeAt(0))
const png = () => new HttpResponse(PNG, {headers: {'Content-Type': 'image/png'}})

describe('annotations', () => {
  it('RV128: fits boxes to the loaded large preview while the small preview is delayed', async () => {
    worker.use(
      http.get('*/files/image-preview-320.jpg', async () => { await delay(1000); return png() }),
      http.get('*/files/image-preview-1920.jpg', () => png()),
    )
    const media = imageEntry({width: 1920, height: 1080,
      previews: ['image-preview-320.jpg', 'image-preview-1920.jpg'],
      objects: [{class: 'car', score: 1, x: 0.1, y: 0.2, width: 0.5, height: 0.4}]})
    const {container} = render(<MemoryRouter><AppContextProvider><div style={{width: 600, height: 400, position: 'relative'}}>
      <MediaViewImage media={media} showAnnotations zoomFactor={1} />
    </div></AppContextProvider></MemoryRouter>)
    await waitFor(() => {
      const box = container.querySelector('.annotation') as HTMLElement
      expect(box.style.left).toBe('60px')
      expect(box.style.top).toBe('80px')
      expect(box.style.width).toBe('300px')
      expect(box.style.height).toBe('160px')
    })
  })
})
