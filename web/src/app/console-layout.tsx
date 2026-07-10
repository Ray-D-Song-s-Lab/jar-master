import { Layout, Typography } from 'antd'
import { Link, Outlet } from 'react-router'
import { getActiveDevice } from '../api/device-target.ts'

const { Header, Content } = Layout

export function ConsoleLayout() {
  const device = getActiveDevice()
  return (
    <Layout className="min-h-screen">
      <Header className="flex items-center bg-slate-900 px-6">
        <Typography.Text className="!text-lg !text-white">JarManage</Typography.Text>
        <Typography.Text className="ml-3 !text-slate-300">{device.deviceName}</Typography.Text>
        <nav className="ml-auto flex gap-4">
          <Link className="text-slate-300 hover:text-white" to="/console/machine">服务器监控</Link>
          <Link className="text-slate-300 hover:text-white" to="/console/groups">分类管理</Link>
          <Link className="text-slate-300 hover:text-white" to="/console/services">服务管理</Link>
          <Link className="text-slate-300 hover:text-white" to="/console/proxies">动态代理</Link>
          <Link className="text-slate-300 hover:text-white" to="/console/firewall">防火墙</Link>
          <Link className="text-slate-300 hover:text-white" to="/console/projects">Jar 部署</Link>
          <Link className="text-slate-300 hover:text-white" to="/console/wars">War 部署</Link>
          <Link className="text-slate-300 hover:text-white" to="/console/ssh">SSH 终端</Link>
          <Link className="text-slate-300 hover:text-white" to="/console/manage">导入导出</Link>
          <Link className="text-slate-300 hover:text-white" to="/console/files">文件管理</Link>
          <Link className="text-slate-300 hover:text-white" to="/console/redis">Redis</Link>
          <Link className="text-slate-300 hover:text-white" to="/console/nginx">Nginx</Link>
          <Link className="text-slate-300 hover:text-white" to="/console/static">静态部署</Link>
          <Link className="text-slate-300 hover:text-white" to="/devices">切换主机</Link>
        </nav>
      </Header>
      <Content className="p-6">
        <Outlet />
      </Content>
    </Layout>
  )
}
