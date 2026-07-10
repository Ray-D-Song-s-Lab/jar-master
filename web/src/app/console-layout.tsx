import { DesktopOutlined, SwapOutlined } from '@ant-design/icons'
import { useQuery } from '@tanstack/react-query'
import type { MenuProps } from 'antd'
import { Breadcrumb, Layout, Menu, Spin, theme, Typography } from 'antd'
import { useDocumentTitle } from '@uidotdev/usehooks'
import { createElement, useEffect, useMemo } from 'react'
import { useLocation, useNavigate } from 'react-router'
import { getActiveDevice } from '../api/device-target.ts'
import { getSystemConfig } from '../features/system/api.ts'
import { CONSOLE_MENU_ITEMS, filterMenuItems, findMenuItemByPath } from './console-menu.ts'
import { getExtraPageLabel, isExtraConsolePath, renderConsolePage, renderConsolePageByPath } from './console-pages.tsx'

const { Header, Content, Sider } = Layout

const headerItems: MenuProps['items'] = [
  { key: 'console', icon: createElement(DesktopOutlined), label: '运维控制台' },
  { key: 'devices', icon: createElement(SwapOutlined), label: '切换主机' },
]

function ConsoleTitle() {
  const device = getActiveDevice()
  useDocumentTitle(device.deviceName)
  return null
}

export function ConsoleLayout() {
  const device = getActiveDevice()
  const location = useLocation()
  const navigate = useNavigate()
  const { token: { colorBgContainer, borderRadiusLG } } = theme.useToken()

  const configQuery = useQuery({ queryKey: ['system-config'], queryFn: getSystemConfig })
  const menuItems = useMemo(
    () => filterMenuItems(configQuery.data?.menuList ?? CONSOLE_MENU_ITEMS.map(item => item.tag).join(';')),
    [configQuery.data?.menuList],
  )

  const activeMenuItem = useMemo(
    () => findMenuItemByPath(location.pathname, menuItems),
    [location.pathname, menuItems],
  )

  const activePageName = useMemo(() => {
    if (activeMenuItem) return activeMenuItem.name
    if (isExtraConsolePath(location.pathname)) return getExtraPageLabel(location.pathname)
    return ''
  }, [activeMenuItem, location.pathname])

  const siderItems: MenuProps['items'] = useMemo(
    () => menuItems.map(item => ({
      key: item.tag,
      icon: createElement(item.icon),
      label: item.name,
    })),
    [menuItems],
  )

  useEffect(() => {
    if (menuItems.length === 0) return
    if (activeMenuItem || isExtraConsolePath(location.pathname)) return
    if (location.pathname === '/console' || location.pathname === '/console/') {
      navigate(menuItems[0].path, { replace: true })
    }
  }, [activeMenuItem, location.pathname, menuItems, navigate])

  const handleHeaderClick: MenuProps['onClick'] = ({ key }) => {
    if (key === 'devices') navigate('/devices')
  }

  const handleSiderClick: MenuProps['onClick'] = ({ key }) => {
    const item = menuItems.find(menuItem => menuItem.tag === key)
    if (item) navigate(item.path)
  }

  const pageContent = activeMenuItem
    ? renderConsolePage(activeMenuItem.tag)
    : isExtraConsolePath(location.pathname)
      ? renderConsolePageByPath(location.pathname)
      : null

  return (
    <Layout style={{ flex: 1, minHeight: 0, display: 'flex', flexDirection: 'column' }}>
      <ConsoleTitle />
      <Header style={{ display: 'flex', alignItems: 'center', flexShrink: 0 }}>
        <Typography.Title level={4} style={{ color: '#fff', margin: 0, marginRight: 24, whiteSpace: 'nowrap' }}>
          JarManage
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
            <Typography.Text ellipsis type="secondary">
              {device.deviceName}
            </Typography.Text>
          </div>
          {configQuery.isLoading ? (
            <div style={{ display: 'flex', justifyContent: 'center', padding: '24px 0' }}>
              <Spin size="small" />
            </div>
          ) : (
            <Menu
              mode="inline"
              selectedKeys={activeMenuItem ? [activeMenuItem.tag] : []}
              style={{ borderInlineEnd: 0 }}
              items={siderItems}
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
              padding: 24,
              margin: 0,
              background: colorBgContainer,
              borderRadius: borderRadiusLG,
              overflow: 'auto',
            }}
          >
            {pageContent ?? <Typography.Text type="secondary">请从左侧菜单选择功能</Typography.Text>}
          </Content>
        </Layout>
      </Layout>
    </Layout>
  )
}