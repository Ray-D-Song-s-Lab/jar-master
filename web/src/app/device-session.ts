import { queryClient } from './query-client.ts'
import { clearConsolePanelCache } from './console-panel-cache.ts'

export function resetDeviceSession() {
  queryClient.clear()
  clearConsolePanelCache()
}
