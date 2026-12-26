import { useMemo } from 'react'
import type { AppConfig } from './AppConfig'

export const useAppConfig = () => useMemo(() => {
  return {title: 'Reveries', ...window.__homeGallery} as AppConfig & {
    shareSession?: boolean
  }
}, [])
