
import { v4 as uuidv4 } from 'uuid';
import type { Event, EventAction } from '@home-gallery/events'
import { pushEvent as pushEventApi, eventStream as eventStreamApi} from './api';
import { UnsavedEventHandler } from './UnsavedEventHandler';
import { type Tag } from './models';
import { EventBus } from './EventBus';

export { fetchAll, getEvents, mapEntriesForBrowser } from './api'

const tagToAction = (tag: Tag): EventAction => {
  if (tag.remove) {
    return {action: 'removeTag', value: tag.name}
  } else {
    return {action: 'addTag', value: tag.name}
  }
}

export const addTags = async (entryIds: string[], tags: Tag[]) => {
  const actions = tags.map(tagToAction);
  const event: Event = {type: 'userAction', id: uuidv4(), targetIds: entryIds, actions };
  return pushEvent(event);
}

const unsavedEventHandler = new UnsavedEventHandler();
export const eventBus = new EventBus()

export const pushEvent = async (event: Event) => {
  unsavedEventHandler.addEvent(event)
  try {
    const response = await pushEventApi(event)
    eventBus.dispatch(event)
    return response
  } catch (error) {
    unsavedEventHandler.removeEvent(event)
    throw error
  }
}

export const eventStream = () => eventStreamApi(
  unsavedEventHandler.middleware(event => eventBus.dispatch(event)),
)
