import { CloseOutlined, LogoutOutlined, SwapOutlined } from '@ant-design/icons'
import { useMutation, useQuery } from '@tanstack/react-query'
import type { MenuProps } from 'antd'
import { Breadcrumb, Button, Layout, Menu, Spin, theme, Typography } from 'antd'
import { useDocumentTitle } from '@uidotdev/usehooks'
import { createElement, useCallback, useMemo, useState } from 'react'
import { Navigate, useLocation, useNavigate } from 'react-router'
import { getActiveDevice } from '../api/device-target.ts'
import { getSystemConfig } from '../features/system/api.ts'
import { getConsoleMenuItems, type ConsoleMenuItem, findMenuItemByPath } from './console-menu.ts'
import { renderConsolePage } from './console-pages.tsx'
import { resetDeviceSession } from './device-session.ts'
import { deleteConsolePanel, getConsolePanel } from './console-panel-cache.ts'
import { logout } from '../features/auth/api.ts'
import { queryClient } from './query-client.ts'

const { Header, Content, Sider } = Layout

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

function ConsoleTitle({ version }: { version?: string }) {
  const device = getActiveDevice()
  useDocumentTitle(version ? `${device.deviceName} - ${version}` : device.deviceName)
  return null
}

export function ConsoleLayout() {
  const device = getActiveDevice()
  const location = useLocation()
  const navigate = useNavigate()
  const { token: { colorBgContainer, borderRadiusLG } } = theme.useToken()
  const [tabs, setTabs] = useState<ConsoleTab[]>([])
  const [activeKey, setActiveKey] = useState<string>()

  const configQuery = useQuery({ queryKey: ['system-config'], queryFn: getSystemConfig })
  const logoutMutation = useMutation({
    mutationFn: logout,
    onSuccess: async () => {
      resetDeviceSession()
      await queryClient.clear()
      navigate('/login', { replace: true })
    },
  })
  const menuItems = useMemo(
    () => getConsoleMenuItems(configQuery.data?.menuList ?? ''),
    [configQuery.data?.menuList],
  )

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

  const handleSiderClick: MenuProps['onClick'] = ({ key }) => {
    const item = menuItems.find(menuItem => menuItem.tag === key)
    if (item) openTab(item)
  }

  const handleTabChange = (key: string) => {
    const tab = visibleTabs.find(item => item.key === key)
    if (!tab) return
    setActiveKey(key)
    navigate(tab.path)
  }

  const closeTab = useCallback((targetKey: string) => {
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

  const tabMenuItems = useMemo<MenuProps['items']>(() => visibleTabs.map(tab => ({
    key: tab.key,
    label: (
      <span style={{ display: 'inline-flex', alignItems: 'center', gap: 8 }}>
        {tab.label}
        <CloseOutlined
          onClick={event => {
            event.stopPropagation()
            closeTab(tab.key)
          }}
        />
      </span>
    ),
  })), [closeTab, visibleTabs])

  const handleTabMenuClick: MenuProps['onClick'] = ({ key }) => {
    handleTabChange(key)
  }

  const activePageName = activeMenuItem?.name ?? ''

  if (menuItems.length > 0 && (location.pathname === '/console' || location.pathname === '/console/')) {
    return <Navigate to={menuItems[0].path} replace />
  }

  return (
    <Layout style={{ flex: 1, minHeight: 0, display: 'flex', flexDirection: 'column' }}>
      <ConsoleTitle version={configQuery.data?.version} />
      <Header style={{ display: 'flex', alignItems: 'center', gap: 16, padding: '0 16px', flexShrink: 0 }}>
        <Typography.Title level={4} style={{ color: '#fff', margin: 0, whiteSpace: 'nowrap', flexShrink: 0 }}>
          ARGUS
        </Typography.Title>
        <Menu
          theme="dark"
          mode="horizontal"
          selectedKeys={currentActiveKey ? [currentActiveKey] : []}
          items={tabMenuItems}
          style={{ flex: 1, minWidth: 0, borderBottom: 'none' }}
          onClick={handleTabMenuClick}
        />
        <Button ghost icon={<SwapOutlined />} style={{ flexShrink: 0 }} onClick={() => { resetDeviceSession(); navigate('/devices') }}>切换主机</Button>
        <Button ghost icon={<LogoutOutlined />} style={{ flexShrink: 0 }} loading={logoutMutation.isPending} onClick={() => logoutMutation.mutate()}>退出</Button>
      </Header>
      <Layout style={{ flex: 1, minHeight: 0 }}>
        <Sider width={200} style={{ background: colorBgContainer }}>
          <div style={{ padding: '16px 24px' }}>
            <Typography.Text ellipsis type="secondary">{device.deviceName}</Typography.Text>
          </div>
          {configQuery.isLoading ? (
            <div style={{ display: 'flex', justifyContent: 'center', padding: '24px 0' }}><Spin size="small" /></div>
          ) : (
            <Menu
              mode="inline"
              selectedKeys={currentActiveKey ? [currentActiveKey] : []}
              style={{ borderInlineEnd: 0 }}
              items={menuItems.map(item => ({
                key: item.tag,
                icon: createElement(item.icon),
                label: item.name,
              }))}
              onClick={handleSiderClick}
            />
          )}
        </Sider>
        <Layout style={{ padding: '0 24px 24px', flex: 1, minHeight: 0, display: 'flex', flexDirection: 'column' }}>
          <Breadcrumb
            style={{ margin: '16px 0', flexShrink: 0 }}
            items={[
              { title: 'ARGUS' },
              { title: device.deviceName },
              ...(activePageName ? [{ title: activePageName }] : []),
            ]}
          />
          <Content
            style={{
              flex: 1,
              minHeight: 0,
              padding: '12px 16px 16px',
              margin: 0,
              background: colorBgContainer,
              borderRadius: borderRadiusLG,
              overflow: 'auto',
            }}
          >
            {visibleTabs.map(tab => (
              <TabPanel key={tab.key} tabKey={tab.key} active={tab.key === currentActiveKey} />
            ))}
          </Content>
        </Layout>
      </Layout>
    </Layout>
  )
}