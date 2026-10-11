import type { AppConfig } from './config/AppConfig'
import type { Entry } from './store/entry'

declare global {
  interface Window {
    __homeGallery?: AppConfig & {entries?: Entry[]}
  }
}

export {}
