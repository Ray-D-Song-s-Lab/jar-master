const panelCache = new Map<string, React.ReactNode>()

export function getConsolePanel(tabKey: string, render: () => React.ReactNode) {
  if (!panelCache.has(tabKey)) {
    panelCache.set(tabKey, render())
  }
  return panelCache.get(tabKey)
}

export function deleteConsolePanel(tabKey: string) {
  panelCache.delete(tabKey)
}

export function clearConsolePanelCache() {
  panelCache.clear()
}
