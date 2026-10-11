import type { Event, EventListener } from '@home-gallery/events'

export class UnsavedEventHandler {
  unsavedEvents: Event[] = [];

  addEvent(event: Event) {
    this.unsavedEvents.push(event);
  }

  removeEvent(event: Event) {
    const index = this.unsavedEvents.findIndex(item => item.id == event.id)
    if (index >= 0)
      this.unsavedEvents.splice(index, 1)
  }

  middleware(onEvent: EventListener) {
    return (event) => {
      const unsavedEvent = this.unsavedEvents.find(item => item.id == event.id);
      if (unsavedEvent) {
        this.removeEvent(unsavedEvent)
      } else {
        onEvent(event);
      }
    }
  }
}
