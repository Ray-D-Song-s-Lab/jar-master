import { useMutation, useQuery } from '@tanstack/react-query'
import { Button, Dropdown, Spinner } from 'react-bootstrap'
import { useDocumentTitle } from '@uidotdev/usehooks'
import { useCallback, useMemo, useState } from 'react'
import { Navigate, useLocation, useNavigate } from 'react-router'
import { getActiveDevice } from '../api/device-target.ts'
import { ConsoleIcon } from './console-icons.tsx'
import { CONSOLE_MENU_GROUPS, findMenuItemByPath, getConsoleMenuItems, type ConsoleMenuItem } from './console-menu.ts'
import { renderConsolePage } from './console-pages.tsx'
import { resetDeviceSession } from './device-session.ts'
import { deleteConsolePanel, getConsolePanel } from './console-panel-cache.ts'
import { logout } from '../features/auth/api.ts'
import { getSystemConfig } from '../features/system/api.ts'
import { queryClient } from './query-client.ts'

interface ConsoleTab {
  key: string
  label: string
  icon: string
  path: string
}

const SIDEBAR_COLLAPSED_KEY = 'jarmaster-sidebar-collapsed'

function loadSidebarCollapsed() {
  return localStorage.getItem(SIDEBAR_COLLAPSED_KEY) === '1'
}

function TabPanel({ tabKey, active }: { tabKey: string; active: boolean }) {
  return (
    <div className="console-tab-panel" hidden={!active}>
      {getConsolePanel(tabKey, () => renderConsolePage(tabKey))}
    </div>
  )
}

function ConsoleTitle({ pageName, deviceName }: { pageName?: string; deviceName: string }) {
  useDocumentTitle(pageName ? `${pageName} - ${deviceName} · JarMaster` : 'JarMaster')
  return null
}

export function ConsoleLayout() {
  const device = getActiveDevice()
  const location = useLocation()
  const navigate = useNavigate()
  const [tabs, setTabs] = useState<ConsoleTab[]>([])
  const [activeKey, setActiveKey] = useState<string>()
  const [collapsed, setCollapsed] = useState(loadSidebarCollapsed)
  const [mobileOpen, setMobileOpen] = useState(false)
  const systemConfigQuery = useQuery({
    queryKey: ['system-config', device.deviceID],
    queryFn: getSystemConfig,
    staleTime: 300_000,
    retry: false,
  })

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

  const toggleCollapsed = () => {
    setCollapsed(previous => {
      const next = !previous
      localStorage.setItem(SIDEBAR_COLLAPSED_KEY, next ? '1' : '0')
      return next
    })
  }

  const openTab = useCallback((item: ConsoleMenuItem) => {
    setTabs(previous => {
      const withActive = activeMenuItem && !previous.some(tab => tab.key === activeMenuItem.tag)
        ? [...previous, { key: activeMenuItem.tag, label: activeMenuItem.name, icon: activeMenuItem.icon, path: activeMenuItem.path }]
        : previous
      return withActive.some(tab => tab.key === item.tag)
        ? withActive
        : [...withActive, { key: item.tag, label: item.name, icon: item.icon, path: item.path }]
    })
    setActiveKey(item.tag)
    setMobileOpen(false)
    if (location.pathname !== item.path) navigate(item.path)
  }, [activeMenuItem, location.pathname, navigate])

  const visibleTabs = useMemo(() => {
    if (!activeMenuItem) return tabs
    if (tabs.some(tab => tab.key === activeMenuItem.tag)) return tabs
    return [...tabs, { key: activeMenuItem.tag, label: activeMenuItem.name, icon: activeMenuItem.icon, path: activeMenuItem.path }]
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
    const nextTabs = visibleTabs.filter(tab => tab.key !== targetKey)
    setTabs(nextTabs)
    if (currentActiveKey !== targetKey) return
    const currentIndex = visibleTabs.findIndex(tab => tab.key === targetKey)
    const fallbackTab = nextTabs[currentIndex] ?? nextTabs[currentIndex - 1] ?? nextTabs[nextTabs.length - 1]
    if (fallbackTab) {
      setActiveKey(fallbackTab.key)
      navigate(fallbackTab.path)
      return
    }
    setActiveKey(undefined)
    navigate(menuItems[0]?.path ?? '/devices', { replace: true })
  }, [currentActiveKey, menuItems, navigate, visibleTabs])

  const closeOtherTabs = useCallback(() => {
    if (!currentActiveKey) return
    const current = visibleTabs.find(tab => tab.key === currentActiveKey)
    if (!current) return
    for (const tab of visibleTabs) {
      if (tab.key !== currentActiveKey) deleteConsolePanel(tab.key)
    }
    setTabs([current])
  }, [currentActiveKey, visibleTabs])

  const closeAllTabs = useCallback(() => {
    for (const tab of visibleTabs) deleteConsolePanel(tab.key)
    setTabs([])
    const first = menuItems[0]
    if (first) {
      setActiveKey(first.tag)
      navigate(first.path, { replace: true })
    }
  }, [menuItems, navigate, visibleTabs])

  const activePageName = activeMenuItem?.name ?? ''
  const hostAddress = device.deviceVisitAddress || '本机节点'

  if (menuItems.length > 0 && (location.pathname === '/console' || location.pathname === '/console/')) {
    return <Navigate to={menuItems[0].path} replace />
  }

  return (
    <div className="console-layout d-flex flex-column">
      <ConsoleTitle pageName={activePageName} deviceName={device.deviceName} />
      <header className="console-topbar d-flex align-items-center flex-shrink-0">
        <div className="d-flex align-items-center gap-1 flex-shrink-0">
          <button
            type="button"
            className="console-icon-btn d-md-none"
            aria-label="展开菜单"
            onClick={() => setMobileOpen(open => !open)}
          >
            <i className="bi bi-list" />
          </button>
          <button
            type="button"
            className="console-icon-btn d-none d-md-inline-flex"
            aria-label={collapsed ? '展开侧边栏' : '收起侧边栏'}
            title={collapsed ? '展开侧边栏' : '收起侧边栏'}
            onClick={toggleCollapsed}
          >
            <i className={`bi ${collapsed ? 'bi-layout-sidebar' : 'bi-layout-sidebar-inset'}`} />
          </button>
          <span className="console-brand ms-1 me-2">
            <span className="console-brand-mark">
              <i className="bi bi-box-seam-fill" />
            </span>
            <span className="d-none d-sm-inline">JarMaster</span>
          </span>
        </div>

        <div className="console-tab-strip" role="tablist">
          {visibleTabs.map(tab => {
            const isActive = tab.key === currentActiveKey
            return (
              <div
                key={tab.key}
                role="tab"
                aria-selected={isActive}
                className={`console-tab ${isActive ? 'is-active' : ''}`}
                onClick={() => handleTabChange(tab.key)}
                onAuxClick={event => {
                  if (event.button === 1) {
                    event.preventDefault()
                    closeTab(tab.key, event)
                  }
                }}
              >
                <ConsoleIcon tag={tab.key} size={14} fallbackIcon={tab.icon} />
                <span>{tab.label}</span>
                <span
                  className="console-tab-close"
                  role="button"
                  aria-label="关闭"
                  onClick={event => closeTab(tab.key, event)}
                >
                  <i className="bi bi-x" />
                </span>
              </div>
            )
          })}
        </div>

        <div className="d-flex align-items-center gap-2 flex-shrink-0">
          {visibleTabs.length > 1 && (
            <Dropdown align="end">
              <Dropdown.Toggle as="button" type="button" className="console-icon-btn" title="标签操作">
                <i className="bi bi-chevron-down" />
              </Dropdown.Toggle>
              <Dropdown.Menu>
                <Dropdown.Item onClick={closeOtherTabs}>关闭其他标签</Dropdown.Item>
                <Dropdown.Item onClick={closeAllTabs}>关闭全部标签</Dropdown.Item>
              </Dropdown.Menu>
            </Dropdown>
          )}
          <button
            type="button"
            className="console-host-pill"
            title={`${device.deviceName} (${hostAddress}) - 点击切换主机`}
            onClick={() => { resetDeviceSession(); navigate('/devices') }}
          >
            <span className="console-host-dot" />
            <span className="text-truncate">{device.deviceName}</span>
            <i className="bi bi-arrow-left-right text-secondary" style={{ fontSize: '0.7rem' }} />
          </button>
          <Button
            variant="outline-secondary"
            size="sm"
            disabled={logoutMutation.isPending}
            onClick={() => logoutMutation.mutate()}
          >
            {logoutMutation.isPending
              ? <Spinner animation="border" size="sm" className="me-1" />
              : <i className="bi bi-box-arrow-right me-1" />}
            <span className="d-none d-sm-inline">退出</span>
          </Button>
        </div>
      </header>

      <div className="console-main d-flex flex-fill">
        <div
          className={`console-sidebar-backdrop ${mobileOpen ? 'is-open' : ''}`}
          onClick={() => setMobileOpen(false)}
        />
        <aside className={`console-sidebar ${collapsed ? 'is-collapsed' : ''} ${mobileOpen ? 'is-mobile-open' : ''}`}>
          {!collapsed && (
            <div className="console-sidebar-host">
              <div className="d-flex align-items-center gap-2">
                <span className="console-host-dot" />
                <span className="fw-semibold text-truncate" style={{ fontSize: '0.8rem' }}>{device.deviceName}</span>
              </div>
              <div className="jm-mono text-secondary text-truncate mt-1" style={{ fontSize: '0.7rem' }}>
                {hostAddress}
              </div>
            </div>
          )}
          <nav className="console-sidebar-nav" aria-label="控制台导航">
            {CONSOLE_MENU_GROUPS.map(group => (
              <div key={group.id} className="console-nav-group">
                {!collapsed && <div className="console-nav-group-label">{group.label}</div>}
                {group.items.map(item => {
                  const active = item.tag === currentActiveKey
                  return (
                    <button
                      key={item.tag}
                      type="button"
                      title={collapsed ? item.name : undefined}
                      className={`console-nav-item ${active ? 'is-active' : ''}`}
                      onClick={() => openTab(item)}
                    >
                      <ConsoleIcon tag={item.tag} size={16} fallbackIcon={item.icon} />
                      {!collapsed && <span className="text-truncate">{item.name}</span>}
                    </button>
                  )
                })}
              </div>
            ))}
          </nav>
          <div className="console-sidebar-footer" title={`JarMaster ${systemConfigQuery.data?.version || ''}`}>
            {collapsed ? (
              <span className="jm-mono tabular-nums text-truncate" style={{ fontSize: '0.68rem' }}>
                {systemConfigQuery.data?.version ?? '...'}
              </span>
            ) : (
              <>
                <span className="text-secondary">版本</span>
                <span className="jm-mono tabular-nums fw-medium text-body">
                  {systemConfigQuery.data?.version ?? '-'}
                </span>
              </>
            )}
          </div>
        </aside>

        <div className="console-workspace d-flex flex-column flex-fill">
          <div className="console-surface">
            <div className="console-page-header">
              <div className="d-flex align-items-center gap-2 min-width-0">
                {activeMenuItem && <ConsoleIcon tag={activeMenuItem.tag} size={15} fallbackIcon={activeMenuItem.icon} />}
                <span className="fw-semibold text-truncate">{activePageName || '控制台'}</span>
                <span className="text-secondary d-none d-sm-inline">/</span>
                <span className="text-secondary d-none d-sm-inline text-truncate" style={{ fontSize: '0.75rem' }}>
                  {device.deviceName}
                </span>
              </div>
              <span className="jm-mono text-secondary d-none d-md-inline" style={{ fontSize: '0.72rem' }}>
                {hostAddress}
              </span>
            </div>
            <main className="console-page-body">
              {visibleTabs.map(tab => (
                <TabPanel key={tab.key} tabKey={tab.key} active={tab.key === currentActiveKey} />
              ))}
            </main>
          </div>
        </div>
      </div>
    </div>
  )
}
