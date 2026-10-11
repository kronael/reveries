import { useMemo } from "react";
import { type AppConfig } from "./AppConfig";
import type { Entry } from '../store/entry'

export type RuntimeAppConfig = AppConfig & {entries?: Entry[]}

const defaultConfig: RuntimeAppConfig = {
  title: 'Home Gallery',
  disabled: [],
  pluginManager: {
    plugins: []
  },
  entries: [],
}

export const useAppConfig = () => {
  return useMemo(() => {
    const injectedConfig = window['__homeGallery'] || {};

    const pluginManager = {
      ...defaultConfig.pluginManager,
      ...injectedConfig.pluginManager
    }

    const result = {
      ...defaultConfig,
      ...injectedConfig,
      pluginManager
    }

    const searchParams = new URLSearchParams(location.search?.substring(1) || '')
    result.disabled ||= []
    result.disabled.push(...searchParams.getAll('disabled').filter(v => !!v))

    return result as RuntimeAppConfig
  }, [])
}
