import { DesktopOutlined, SwapOutlined } from '@ant-design/icons'
import { useQuery } from '@tanstack/react-query'
import type { MenuProps } from 'antd'
import { Breadcrumb, Layout, Menu, Spin, Tabs, theme, Typography } from 'antd'
import { useDocumentTitle } from '@uidotdev/usehooks'
import { createElement, useCallback, useMemo, useState } from 'react'
import { Navigate, useLocation, useNavigate } from 'react-router'
import { getActiveDevice } from '../api/device-target.ts'
import { getSystemConfig } from '../features/system/api.ts'
import { getConsoleMenuItems, type ConsoleMenuItem, findMenuItemByPath } from './console-menu.ts'
import { renderConsolePage } from './console-pages.tsx'

const { Header, Content, Sider } = Layout

interface ConsoleTab {
  key: string
  label: string
  path: string
}

const headerItems: MenuProps['items'] = [
  { key: 'console', icon: createElement(DesktopOutlined), label: '运维控制台' },
  { key: 'devices', icon: createElement(SwapOutlined), label: '切换主机' },
]

const panelCache = new Map<string, React.ReactNode>()

function TabPanel({ tabKey, active }: { tabKey: string; active: boolean }) {
  if (!panelCache.has(tabKey)) {
    panelCache.set(tabKey, renderConsolePage(tabKey))
  }
  return (
    <div style={{ height: '100%', overflow: 'auto', paddingTop: 8, display: active ? 'block' : 'none' }}>
      {panelCache.get(tabKey)}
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

  const handleHeaderClick: MenuProps['onClick'] = ({ key }) => {
    if (key === 'devices') navigate('/devices')
  }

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

  const handleTabEdit = (targetKey: string | React.MouseEvent | React.KeyboardEvent, action: 'add' | 'remove') => {
    if (action !== 'remove' || typeof targetKey !== 'string') return
    panelCache.delete(targetKey)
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
  }

  const activePageName = activeMenuItem?.name ?? ''

  if (menuItems.length > 0 && (location.pathname === '/console' || location.pathname === '/console/')) {
    return <Navigate to={menuItems[0].path} replace />
  }

  return (
    <Layout style={{ flex: 1, minHeight: 0, display: 'flex', flexDirection: 'column' }}>
      <ConsoleTitle version={configQuery.data?.version} />
      <Header style={{ display: 'flex', alignItems: 'center', flexShrink: 0 }}>
        <Typography.Title level={4} style={{ color: '#fff', margin: 0, marginRight: 24, whiteSpace: 'nowrap' }}>
          JarManage{configQuery.data?.version ? ` ${configQuery.data.version}` : ''}
        </Typography.Title>
        <Menu
          theme="dark"
          mode="horizontal"
          selectedKeys={['console']}
          items={headerItems}
          style={{ flex: 1, minWidth: 0 }}
          onClick={handleHeaderClick}
        />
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
              { title: 'JarManage' },
              { title: device.deviceName },
              ...(activePageName ? [{ title: activePageName }] : []),
            ]}
          />
          <Content
            style={{
              flex: 1,
              minHeight: 0,
              display: 'flex',
              flexDirection: 'column',
              padding: 16,
              margin: 0,
              background: colorBgContainer,
              borderRadius: borderRadiusLG,
              overflow: 'hidden',
            }}
          >
            <Tabs
              hideAdd
              type="editable-card"
              destroyOnHidden={false}
              activeKey={currentActiveKey}
              style={{ flex: 1, minHeight: 0 }}
              items={visibleTabs.map(tab => ({
                key: tab.key,
                label: tab.label,
                closable: true,
                children: <TabPanel tabKey={tab.key} active={tab.key === currentActiveKey} />,
              }))}
              onChange={handleTabChange}
              onEdit={handleTabEdit}
            />
          </Content>
        </Layout>
      </Layout>
    </Layout>
  )
}