import { render, screen, waitFor } from '@testing-library/react'
import { describe, expect, it, vi } from 'vitest'
import { userEvent } from 'vitest/browser'

import { type Tag } from '../api/models'
import { MultiTagDialog } from './tag-dialog'

const saveTyped = async (text: string): Promise<Tag[]> => {
  const onSubmit = vi.fn()
  render(<MultiTagDialog onCancel={() => undefined} onSubmit={onSubmit} />)
  await userEvent.fill(screen.getByRole('textbox', {name: 'Tags'}), text)
  await userEvent.click(screen.getByRole('button', {name: 'Add Tags'}))
  await waitFor(() => expect(onSubmit).toHaveBeenCalled())
  return onSubmit.mock.calls[0][0].tags
}

describe('tag dialog final tags', () => {
  it.fails('RV124: the help example "-removeTag" saved with the button removes removeTag', async () => {
    expect(await saveTyped('-removeTag')).toEqual([{name: 'removeTag', remove: true}])
  })

  it.fails('RV124: pending input is trimmed like a committed tag', async () => {
    expect(await saveTyped('  holiday  ')).toEqual([{name: 'holiday', remove: false}])
  })

  it.fails('RV125: pasting "a,b,c" creates three tags', async () => {
    const tags = await saveTyped('a,b,c')
    expect(tags.map(tag => tag.name)).toEqual(['a', 'b', 'c'])
  })
})
