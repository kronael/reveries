import { describe, expect, it } from 'vitest'

import { imageEntry } from '../test/fixtures'
import { useEntryStore } from './entry-store'
import { useEventStore } from './event-store'

describe('event replay', () => {
  it.fails('RV163: a remove pushed by the server before events.json loads still removes the tag', () => {
    useEntryStore.getState().setAllEntries([imageEntry({id: 'e1', tags: []})])
    const {addEvents, reapplyEvents} = useEventStore.getState()
    addEvents([{type: 'userAction', id: 'remove', date: '2024-02-02T00:00:00.000Z', targetIds: ['e1'], actions: [{action: 'removeTag', value: 'foo'}]}])
    addEvents([{type: 'userAction', id: 'add', date: '2024-01-01T00:00:00.000Z', targetIds: ['e1'], actions: [{action: 'addTag', value: 'foo'}]}])
    reapplyEvents()
    expect(useEntryStore.getState().id2Entries.e1.tags).not.toContain('foo')
  })
})
