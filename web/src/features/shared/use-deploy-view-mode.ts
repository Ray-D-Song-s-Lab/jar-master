import { useCallback, useSyncExternalStore } from 'react'

export type ViewMode = 'table' | 'card'

const STORAGE_KEY = 'jarmaster-deploy-view-mode'
const VIEW_MODE_EVENT = 'jarmaster:view-mode-change'

function getSnapshot(): ViewMode {
  return localStorage.getItem(STORAGE_KEY) === 'card' ? 'card' : 'table'
}

const getServerSnapshot = (): ViewMode => 'table'

function subscribe(callback: () => void) {
  const onStorage = (event: StorageEvent) => {
    if (event.key === STORAGE_KEY) callback()
  }
  window.addEventListener('storage', onStorage)
  window.addEventListener(VIEW_MODE_EVENT, callback)
  return () => {
    window.removeEventListener('storage', onStorage)
    window.removeEventListener(VIEW_MODE_EVENT, callback)
  }
}

export function useDeployViewMode(): [ViewMode, (mode: ViewMode) => void] {
  const mode = useSyncExternalStore<ViewMode>(subscribe, getSnapshot, getServerSnapshot)
  const setMode = useCallback((next: ViewMode) => {
    localStorage.setItem(STORAGE_KEY, next)
    window.dispatchEvent(new Event(VIEW_MODE_EVENT))
  }, [])
  return [mode, setMode]
}
