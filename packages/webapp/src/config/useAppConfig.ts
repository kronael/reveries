import { useMemo } from 'react'
import type { AppConfig } from './AppConfig'

export const useAppConfig = () => useMemo(() => {
  const config = window.__homeGallery || {}
  const flags = new URLSearchParams(location.search).getAll('disabled')
  return {title: 'Reveries', ...config,
    disabled: [...(config.disabled || []), ...flags]} as AppConfig
}, [])
