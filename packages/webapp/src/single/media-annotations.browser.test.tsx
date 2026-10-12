import { render } from '@testing-library/react'
import { HttpResponse, delay, http } from 'msw'
import { MemoryRouter } from 'react-router-dom'
import { beforeAll, describe, expect, it } from 'vitest'
import { page } from 'vitest/browser'

import { imageEntry } from '../test/fixtures'
import { worker } from '../test/server'
import { MediaViewImage } from './MediaViewImage'

const PNG = Uint8Array.from(atob('iVBORw0KGgoAAAANSUhEUgAAAB4AAAAUCAIAAAAVyRqTAAAAHUlEQVR4nGNooBlgGDV61OhRo0eNHjV61OihaDQA+o2ELgHZadsAAAAASUVORK5CYII='), c => c.charCodeAt(0))

const png = () => new HttpResponse(PNG, {headers: {'Content-Type': 'image/png'}})

const car = {class: 'car', score: 1, x: 0.1, y: 0.2, width: 0.5, height: 0.4}

describe('annotations', () => {
  beforeAll(async () => { await page.viewport(1400, 900) })

  it.fails('RV128: boxes are placed from the loaded preview size when the large preview arrives first', async () => {
    worker.use(
      http.get('*/files/image-preview-320.jpg', async () => { await delay(400); return png() }),
      http.get('*/files/image-preview-1920.jpg', () => png()),
    )
    const entry = imageEntry({
      width: 1920,
      height: 1080,
      previews: ['image-preview-320.jpg', 'image-preview-1920.jpg'],
      objects: [car],
    })
    const {container} = render(
      <MemoryRouter>
        <style>{'.relative{position:relative}.absolute{position:absolute}.w-full{width:100%}.h-full{height:100%}.object-contain{object-fit:contain}'}</style>
        <div style={{width: 600, height: 400, position: 'relative'}}>
          <MediaViewImage media={entry} showAnnotations={true} zoomFactor={1} />
        </div>
      </MemoryRouter>,
    )
    await new Promise(r => setTimeout(r, 1500))
    const box = container.querySelector('div.absolute.border') as HTMLElement
    expect(box.style.top).toMatch(/^\d+px$/)
    expect(box.style.height).toMatch(/^\d+px$/)
  })
})
