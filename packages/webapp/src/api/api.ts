import type { Event } from '@home-gallery/events'
import { fetchJsonWorker } from '../utils/fetch-json-worker'
import { byPreviewSize } from '../utils/preview'
import { toAbsoluteUrl } from '../utils/toAbsoluteUrl'

export const mapEntriesForBrowser = entry => {
  entry.shortId = entry.id.substring(0, 12)
  if (entry.previews?.length) {
    entry.previews.sort(byPreviewSize)
  }
  if (entry.textCache) {
    entry.textCache = false
  }
  if (entry.lat && !entry.latitude && entry.lon && !entry.longitude) {
    entry.latitude = +entry.lat
    entry.longitude = +entry.lon
  }

  return entry;
}

export const fetchAll = async (limits, onChunk) => {
  let limitIndex = 0;
  let offset = 0;
  const MAX_CHUNK_DURATION = 3 * 1000
  const t0 = Date.now()

  const increaseLimit = (offset, limit, chunkStart) => {
    const chunkDuration = Date.now() - chunkStart
    if (limitIndex >= limits.length - 1
        || chunkDuration > MAX_CHUNK_DURATION
        || limit != limits[limitIndex]
        || offset % limits[limitIndex + 1] != 0) {
      return
    }
    limitIndex++;
  }

  const next = async () => {
    let url = `api/database.json?offset=${offset}`;
    let limit = limits[limitIndex];
    if (limit > 0) {
      url += `&limit=${limit}`
      offset += limit
    }
    let chunkStart = Date.now()
    return await fetchJsonWorker(url)
      .then(database => {
        if (!database.data || !database.data.length) {
          return;
        }
        const entries = database.data;
        onChunk(entries);
        if (entries.length == limit) {
          increaseLimit(offset, limit, chunkStart);
          return next();
        }
      });
  }

  console.log(`Fetching all entries by database chunks`)
  return Promise.all([next(), next()])
    .then(() => {
      console.log(`Fetched all entries in ${Date.now() - t0}ms`)
    })
}

export const getEvents = () => fetchJsonWorker(`api/events.json`)

export const getTree = async (hash: string) => fetchJsonWorker(`api/database/tree/${hash}.json`)

const eventSourceReconnectTimeoutMax = 2 * 60 * 1000;

export interface ServerEvent {
  type: string;
  id: string;
  date: string;
  action?: string;
}

export declare type ServerEventListener = (event: ServerEvent) => void;

export const eventStream = (onEvent) => {
  let active = true
  let events: EventSource | undefined
  let reconnectTimer: ReturnType<typeof setTimeout> | undefined
  let reconnectTimeout = 1000

  const connect = () => {
    if (!active)
      return

    events = new EventSource(toAbsoluteUrl('api/events/stream'))
    events.addEventListener('open', () => {
      reconnectTimeout = 1000
    })
    events.addEventListener('message', (event: MessageEvent) => {
      try {
        const data = JSON.parse(event.data)
        if (data.type == 'pong')
          console.log(`Connected to server events`)
        onEvent(data)
      } catch (error) {
        console.log(`Could not read Event: ${error}`)
      }
    })
    events.addEventListener('error', event => {
      console.log(`EventSource error. Try to reconnect ${JSON.stringify(event)}`)
      events?.close()
      events = undefined
      if (!active || reconnectTimer !== undefined)
        return
      reconnectTimer = setTimeout(() => {
        reconnectTimer = undefined
        connect()
      }, reconnectTimeout)
      reconnectTimeout = Math.min(eventSourceReconnectTimeoutMax, reconnectTimeout * 2)
    })
  }

  connect()
  return () => {
    active = false
    if (reconnectTimer !== undefined) {
      clearTimeout(reconnectTimer)
      reconnectTimer = undefined
    }
    events?.close()
  }
}

export const pushEvent = async (event: Event) => {
  console.log(`push event `, event);

  const response = await fetch(toAbsoluteUrl(`api/events`), {
    method: 'POST',
    mode: 'cors',
    headers: {
      'Content-Type': 'application/json'
    },
    body: JSON.stringify(event)
  });
  const body = await response.text()
  if (!response.ok) {
    const detail = body.trim() || `HTTP ${response.status}`
    throw new Error(`Could not save tags: ${detail}`)
  }
  return body
}
