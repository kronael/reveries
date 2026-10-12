import { useCallback } from 'react';

import { useEntryStore } from '../store/entry-store'
import { mapEntriesForBrowser } from '../api/ApiService';
import { type Entry } from '../store/entry';

export const useOnEntries = () => {
  const setAllEntries = useEntryStore(state => state.setAllEntries);

  const onEntries = useCallback((newEntries: Entry[]) => {
    setAllEntries(newEntries.map(mapEntriesForBrowser))
  }, [setAllEntries])

  return onEntries
}
