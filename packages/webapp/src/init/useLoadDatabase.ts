import { useEffect } from 'react'

import { eventBus, fetchAll } from '../api/ApiService'
import { useAppConfig } from '../config/useAppConfig'
import { createOfflineDatabase } from '../offline'
import { type Entry } from '../store/entry'
import { useEventStore } from '../store/event-store'
import { useSearchStore } from '../store/search-store'
import { toAbsoluteUrl } from '../utils/toAbsoluteUrl'
import { getActionableErrorMessage } from './errorMessage'
import { useOnEntries } from './useOnEntries'

export const useLoadDatabase = () => {
  const reapplyEvents = useEventStore(state => state.reapplyEvents)
  const setSearchError = useSearchStore(state => state.setError)
  const appConfig = useAppConfig()
  const onEntries = useOnEntries()

  useEffect(() => {
    let active = true
    let closeOfflineDatabase = () => {}
    let removeReloadListener = () => {}
    const bootstrapEntries = appConfig.entries || []

    onEntries(bootstrapEntries)
    if (appConfig.disabled?.includes('database')) return

    function clearError() {
      if (active) setSearchError(undefined, 'database')
    }

    function showError(prefix: string, error: unknown) {
      if (!active) return
      const message = `${prefix}: ${getActionableErrorMessage(error)}`
      setSearchError(message, 'database')
    }

    function completeSync() {
      if (!active) return
      reapplyEvents()
      clearError()
    }

    function onDatabaseReloaded(run: () => Promise<void>) {
      return eventBus.addEventListener('server', (event: {action?: string}) => {
        if (event.action !== 'databaseReloaded') return
        console.log('Reload database due server event')
        void run().catch(error => showError('Failed to reload database', error))
      })
    }

    async function loadOfflineDatabase() {
      console.log('Use offline database for entries')
      const baseUrl = toAbsoluteUrl()
      const offlineDatabase = createOfflineDatabase(baseUrl)
      offlineDatabase.onEntries = entries => {
        if (active) onEntries(entries)
      }
      closeOfflineDatabase = () => offlineDatabase.close()
      let openDatabase: Promise<void> | undefined

      async function open() {
        if (!openDatabase) {
          openDatabase = offlineDatabase.open().catch(error => {
            openDatabase = undefined
            throw error
          })
        }
        await openDatabase
      }

      async function sync() {
        console.log('Reload offline database from server')
        await open()
        if (!active) {
          offlineDatabase.close()
          return
        }
        await offlineDatabase.sync()
        completeSync()
      }

      removeReloadListener = onDatabaseReloaded(sync)
      await sync()
    }

    async function loadLegacyDatabase() {
      console.log('Use paged database requests for entries')
      const chunkLimits = [1000, 2000, 4000, 8000, 16000, 32000]
      let syncTail = Promise.resolve()

      async function sync() {
        if (!active) return
        console.log('Loading database from server')
        let entries: Entry[] = []
        await fetchAll(chunkLimits, (chunk: Entry[]) => {
          entries = entries.concat(chunk)
        })
        if (active) onEntries(entries)
        completeSync()
      }

      function runSync() {
        const result = syncTail.then(sync, sync)
        syncTail = result
        return result
      }

      removeReloadListener = onDatabaseReloaded(runSync)
      await runSync()
    }

    async function loadDatabase() {
      const offlineDisabled = appConfig.disabled?.includes('offlineDatabase')
      const indexedDatabaseUnavailable =
        typeof globalThis.indexedDB === 'undefined'
      if (offlineDisabled || indexedDatabaseUnavailable) {
        if (offlineDisabled) {
          console.log('Feature offline database is disabled')
        }
        try {
          await loadLegacyDatabase()
        } catch (error) {
          showError('Failed to load database', error)
        }
        return
      }

      try {
        await loadOfflineDatabase()
      } catch (error) {
        showError('Failed to load database', error)
      }
    }

    void loadDatabase()

    return () => {
      active = false
      removeReloadListener()
      closeOfflineDatabase()
    }
  }, [])
}
