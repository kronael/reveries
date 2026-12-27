import type { AppConfig } from './config/AppConfig'
import type { Page } from './api/models'

declare global {
  interface Window {
    __homeGallery?: AppConfig & {searchPage?: Page, searchQuery?: string, shareSession?: boolean, generation?: number,
      user?: {username: string, name?: string, picture?: string, follows?: string[], admin?: boolean, move?: boolean, trashDays?: number}}
  }
}

export {}
