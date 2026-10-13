import type { AppConfig } from './config/AppConfig'
import type { Page } from './api/models'

declare global {
  interface Window {
    __homeGallery?: AppConfig & {searchPage?: Page, searchQuery?: string}
  }
}

export {}
