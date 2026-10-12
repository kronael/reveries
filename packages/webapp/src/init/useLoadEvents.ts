import { useEffect } from 'react';

import { useEventStore } from '../store/event-store'
import { getEvents, eventStream, eventBus } from '../api/ApiService';
import { useAppConfig } from '../config/useAppConfig'

export const useLoadEvents = () => {
  const addEvents = useEventStore(state => state.addEvents);
  const appConfig = useAppConfig()

  useEffect(() => {
    let active = true
    const fetchEvents = () => getEvents()
      .then(events => active && addEvents(events?.data || []))
      .catch(e => {
        console.log(`Could not fetch intitial events: ${e}`);
      })
    const removeListener = eventBus.addEventListener(
      'userAction',
      event => addEvents([event]),
    )

    let closeStream = () => {}
    if (!appConfig.disabled?.includes('serverEvents')) {
      closeStream = eventStream()
    } else {
      console.log('Feature event stream is disabled')
    }

    if (!appConfig.disabled?.includes('events')) {
      fetchEvents()
    }

    return () => {
      active = false
      removeListener()
      closeStream()
    }
  }, [])
}
