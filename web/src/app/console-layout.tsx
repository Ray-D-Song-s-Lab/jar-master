import { useMutation } from '@tanstack/react-query'
import { Breadcrumb, Button, Nav, Spinner } from 'react-bootstrap'
import { useDocumentTitle } from '@uidotdev/usehooks'
import { useCallback, useMemo, useState } from 'react'
import { Navigate, useLocation, useNavigate } from 'react-router'
import { getActiveDevice } from '../api/device-target.ts'
import { getConsoleMenuItems, type ConsoleMenuItem, findMenuItemByPath } from './console-menu.ts'
import { renderConsolePage } from './console-pages.tsx'
import { resetDeviceSession } from './device-session.ts'
import { deleteConsolePanel, getConsolePanel } from './console-panel-cache.ts'
import { logout } from '../features/auth/api.ts'
import { queryClient } from './query-client.ts'

interface ConsoleTab {
  key: string
  label: string
  path: string
}

function TabPanel({ tabKey, active }: { tabKey: string; active: boolean }) {
  return (
    <div style={{ height: '100%', overflow: 'auto', display: active ? 'block' : 'none' }}>
      {getConsolePanel(tabKey, () => renderConsolePage(tabKey))}
    </div>
  )
}

function ConsoleTitle() {
  useDocumentTitle('JarMaster')
  return null
}

export function ConsoleLayout() {
  const device = getActiveDevice()
  const location = useLocation()
  const navigate = useNavigate()
  const [tabs, setTabs] = useState<ConsoleTab[]>([])
  const [activeKey, setActiveKey] = useState<string>()

  const logoutMutation = useMutation({
    mutationFn: logout,
    onSuccess: async () => {
      resetDeviceSession()
      await queryClient.clear()
      navigate('/login', { replace: true })
    },
  })
  const menuItems = useMemo(() => getConsoleMenuItems(), [])

  const activeMenuItem = useMemo(
    () => findMenuItemByPath(location.pathname, menuItems),
    [location.pathname, menuItems],
  )

  const openTab = useCallback((item: ConsoleMenuItem) => {
    setTabs(previous => previous.some(tab => tab.key === item.tag)
      ? previous
      : [...previous, { key: item.tag, label: item.name, path: item.path }])
    setActiveKey(item.tag)
    if (location.pathname !== item.path) navigate(item.path)
  }, [location.pathname, navigate])

  const visibleTabs = useMemo(() => {
    if (!activeMenuItem) return tabs
    if (tabs.some(tab => tab.key === activeMenuItem.tag)) return tabs
    return [...tabs, { key: activeMenuItem.tag, label: activeMenuItem.name, path: activeMenuItem.path }]
  }, [activeMenuItem, tabs])

  const currentActiveKey = activeMenuItem?.tag ?? activeKey

  const handleTabChange = (key: string) => {
    const tab = visibleTabs.find(item => item.key === key)
    if (!tab) return
    setActiveKey(key)
    navigate(tab.path)
  }

  const closeTab = useCallback((targetKey: string, event?: React.MouseEvent) => {
    event?.stopPropagation()
    deleteConsolePanel(targetKey)
    const nextTabs = tabs.filter(tab => tab.key !== targetKey)
    setTabs(nextTabs)
    if (currentActiveKey !== targetKey) return
    const nextTab = nextTabs[nextTabs.length - 1] ?? visibleTabs.filter(tab => tab.key !== targetKey).at(-1)
    if (nextTab) {
      setActiveKey(nextTab.key)
      navigate(nextTab.path)
      return
    }
    setActiveKey(undefined)
    navigate(menuItems[0]?.path ?? '/devices', { replace: true })
  }, [currentActiveKey, menuItems, navigate, tabs, visibleTabs])

  const activePageName = activeMenuItem?.name ?? ''

  if (menuItems.length > 0 && (location.pathname === '/console' || location.pathname === '/console/')) {
    return <Navigate to={menuItems[0].path} replace />
  }

  return (
    <div className="page d-flex flex-column flex-fill min-vh-0">
      <ConsoleTitle />
      <header className="navbar navbar-dark px-3 flex-shrink-0 align-items-center d-print-none" data-bs-theme="dark">
        <span className="navbar-brand text-nowrap flex-shrink-0">ARGUS</span>
        <Nav variant="tabs" className="console-tabs flex-fill border-0 ms-3 me-3 overflow-auto flex-nowrap">
          {visibleTabs.map(tab => (
            <Nav.Item key={tab.key}>
              <Nav.Link
                active={tab.key === currentActiveKey}
                onClick={() => handleTabChange(tab.key)}
                className="text-nowrap d-inline-flex align-items-center gap-2"
              >
                {tab.label}
                <i
                  className="bi bi-x-lg"
                  role="button"
                  aria-label="关闭"
                  onClick={event => closeTab(tab.key, event)}
                />
              </Nav.Link>
            </Nav.Item>
          ))}
        </Nav>
        <div className="d-flex gap-2 flex-shrink-0">
          <Button
            variant="outline-light"
            size="sm"
            onClick={() => { resetDeviceSession(); navigate('/devices') }}
          >
            <i className="bi bi-arrow-left-right me-1" />
            切换主机
          </Button>
          <Button
            variant="outline-light"
            size="sm"
            disabled={logoutMutation.isPending}
            onClick={() => logoutMutation.mutate()}
          >
            {logoutMutation.isPending ? <Spinner animation="border" size="sm" className="me-1" /> : <i className="bi bi-box-arrow-right me-1" />}
            退出
          </Button>
        </div>
      </header>
      <div className="d-flex flex-fill min-vh-0">
        <aside className="console-sidebar bg-surface border-end flex-shrink-0 overflow-auto">
          <div className="px-3 py-3 text-secondary text-truncate">{device.deviceName}</div>
          <Nav variant="pills" className="nav-vertical px-2 pb-3">
            {menuItems.map(item => (
              <Nav.Link
                key={item.tag}
                active={item.tag === currentActiveKey}
                onClick={() => openTab(item)}
                className="d-flex align-items-center gap-2"
              >
                <span className="nav-link-icon"><i className={`bi ${item.icon}`} /></span>
                {item.name}
              </Nav.Link>
            ))}
          </Nav>
        </aside>
        <div className="page-wrapper d-flex flex-column flex-fill min-vh-0 px-4">
          <div className="page-header d-print-none flex-shrink-0">
            <Breadcrumb className="breadcrumb-arrows">
              <Breadcrumb.Item active={!activePageName}>ARGUS</Breadcrumb.Item>
              <Breadcrumb.Item active={!activePageName}>{device.deviceName}</Breadcrumb.Item>
              {activePageName && <Breadcrumb.Item active>{activePageName}</Breadcrumb.Item>}
            </Breadcrumb>
          </div>
          <div className="page-body d-flex flex-column flex-fill min-h-0 mt-2">
            <main className="card flex-fill min-h-0 mb-0">
              <div className="card-body console-content">
                {visibleTabs.map(tab => (
                  <TabPanel key={tab.key} tabKey={tab.key} active={tab.key === currentActiveKey} />
                ))}
              </div>
            </main>
          </div>
        </div>
      </div>
    </div>
  )
}
