import { render, screen } from '@testing-library/react'
import { describe, expect, it } from 'vitest'
import { userEvent } from 'vitest/browser'

import { imageEntry } from '../test/fixtures'
import { MediaNav } from './MediaNav'
import { MediaViewImage } from './MediaViewImage'
import { MediaViewVideo } from './MediaViewVideo'
import { Details } from './Details'
import { SingleTagDialogProvider } from '../dialog/tag-dialog-provider'

describe('media elements', () => {
  /** SFace descriptors omit measurements; legacy measurements remain visible. */
  it('renders real face metadata without fabricated ages', () => {
    const entry = imageEntry({faces: [
      {gender: 'unknown', descriptorModel: 'opencv/face_recognition_sface@revision'},
      {gender: 'female', age: 22.3, descriptorModel: 'face-api'},
      {gender: 'unknown', age: 0, descriptorModel: 'opencv/face_recognition_sface@revision'},
    ]})
    render(<SingleTagDialogProvider><Details entry={entry} dispatch={() => undefined} /></SingleTagDialogProvider>)
    expect(screen.getAllByText('Face')).toHaveLength(2)
    expect(screen.getByText('female (~22y)')).not.toBeNull()
    expect(screen.queryByText(/unknown|~0y/)).toBeNull()
  })

  it('renders named image and video media with prefix-relative URLs', () => {
    const image = imageEntry()
    const imageView = render(<MediaViewImage media={image} showAnnotations={false} zoomFactor={1} />)
    expect(screen.getByRole('img', {name: 'Trips/Summer image.jpg'})).not.toBeNull()
    imageView.unmount()

    const video = imageEntry({
      type: 'video',
      files: [{index: 'Camera roll', filename: 'Trips/clip.mp4', size: 4096, type: 'video'}],
      previews: ['image-preview-1024.jpg', 'video-preview-720.mp4'],
    })
    const {container} = render(<MediaViewVideo media={video} dispatch={() => undefined} />)
    const videoElement = container.querySelector('video')
    const source = container.querySelector('source')
    expect(videoElement?.getAttribute('aria-label')).toBe('Trips/clip.mp4')
    expect(videoElement?.hasAttribute('controls')).toBe(true)
    expect(new URL(source?.src || '').pathname).toContain('/files/video-preview-720.mp4')
  })

  it('exposes keyboard-operable media navigation controls', async () => {
    const actions: string[] = []
    const current = imageEntry({similarityHash: 'AAAA'})
    render(<MediaNav current={current} prev={imageEntry({id: 'prev'})} next={imageEntry({id: 'next'})} listLocation={{pathname: '/'}} dispatch={({type}) => actions.push(type)} />)
    const next = screen.getByRole('button', {name: 'Show next media'})
    next.focus()
    await userEvent.keyboard('{Enter}')
    expect(actions).toContain('next')
    expect(screen.getByRole('button', {name: 'Show similar images'})).not.toBeNull()
    expect(screen.getByRole('button', {name: 'Show media details'})).not.toBeNull()
  })
})
