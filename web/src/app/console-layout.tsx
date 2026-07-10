import { Layout, Typography } from 'antd'
import { Outlet } from 'react-router'
import { getActiveDevice } from '../api/device-target.ts'

const { Header, Content } = Layout

export function ConsoleLayout() {
  const device = getActiveDevice()
  return (
    <Layout className="min-h-screen">
      <Header className="flex items-center bg-slate-900 px-6">
        <Typography.Text className="!text-lg !text-white">JarManage</Typography.Text>
        <Typography.Text className="ml-3 !text-slate-300">{device.deviceName}</Typography.Text>
      </Header>
      <Content className="p-6">
        <Outlet />
      </Content>
    </Layout>
  )
}
