import { act, render, screen } from '@testing-library/react'
import { describe, expect, it, vi } from 'vitest'

import { eventBus } from '../api/ApiService'
import { useLoadEvents } from './useLoadEvents'
import { useEventStore } from '../store/event-store'

type Listener = (event: Event | MessageEvent) => void

class FakeEventSource {
  static instances: FakeEventSource[] = []
  listeners = new Map<string, Listener[]>()
  closed = false

  constructor(public url: string) {
    FakeEventSource.instances.push(this)
  }

  addEventListener(type: string, listener: Listener) {
    this.listeners.set(type, [...(this.listeners.get(type) || []), listener])
  }

  emit(type: string, event: Event | MessageEvent = new Event(type)) {
    this.listeners.get(type)?.forEach(listener => listener(event))
  }

  close() {
    this.closed = true
  }
}

const EventHarness = () => {
  useLoadEvents()
  const count = useEventStore(state => state.events.length)
  return <output aria-label="Event count">{count}</output>
}

describe('event stream lifecycle', () => {
  it('removes browser listeners and cancels reconnect after unmount', () => {
    vi.useFakeTimers()
    FakeEventSource.instances = []
    vi.stubGlobal('EventSource', FakeEventSource)
    window.__homeGallery = {disabled: ['events']}

    const view = render(<EventHarness />)
    expect(FakeEventSource.instances).toHaveLength(1)
    expect(new URL(FakeEventSource.instances[0].url).pathname).toContain('/api/events/stream')

    act(() => eventBus.dispatch({
      type: 'userAction', id: 'local-1', targetIds: [], actions: [],
    }))
    expect(screen.getByLabelText('Event count').textContent).toBe('1')

    act(() => FakeEventSource.instances[0].emit('error'))
    view.unmount()
    expect(FakeEventSource.instances[0].closed).toBe(true)
    act(() => FakeEventSource.instances[0].emit('error'))
    act(() => vi.advanceTimersByTime(10_000))
    expect(FakeEventSource.instances).toHaveLength(1)

    act(() => eventBus.dispatch({
      type: 'userAction', id: 'local-2', targetIds: [], actions: [],
    }))
    expect(useEventStore.getState().events).toHaveLength(1)
    vi.useRealTimers()
    vi.unstubAllGlobals()
  })
})
