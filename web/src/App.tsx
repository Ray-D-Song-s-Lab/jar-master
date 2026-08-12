import { App as AntdApp, ConfigProvider, theme } from 'antd'
import { useDocumentTitle } from '@uidotdev/usehooks'
import { Navigate, Route, Routes } from 'react-router'
import { ConsoleLayout } from './app/console-layout.tsx'
import { ConsoleHome, NotFound, RedisConfigError, RedisDisabledError, ServerError } from './app/pages.tsx'
import { DevicePage } from './features/devices/device-page.tsx'
import { MachinePage } from './features/machine/machine-page.tsx'
import { GroupPage } from './features/groups/group-page.tsx'
import { ServicePage } from './features/services/service-page.tsx'
import { ProxyPage } from './features/proxies/proxy-page.tsx'
import { FirewallPage } from './features/firewall/firewall-page.tsx'
import { ProjectPage } from './features/projects/project-page.tsx'
import { WarPage } from './features/wars/war-page.tsx'
import { SshPage } from './features/ssh/ssh-page.tsx'
import { ManagePage } from './features/manage/manage-page.tsx'
import { SystemFilePage } from './features/files/system-file-page.tsx'
import { RabbitmqPage } from './features/rabbitmq/rabbitmq-page.tsx'
import { RedisPage } from './features/redis/redis-page.tsx'
import { NginxPage } from './features/nginx/nginx-page.tsx'
import { StaticPage } from './features/static/static-page.tsx'
import { LoginPage } from './features/auth/login-page.tsx'

function Title() {
  useDocumentTitle('JarManage')
  return null
}

function App() {
  return (
    <ConfigProvider theme={{ algorithm: theme.compactAlgorithm, token: { colorPrimary: '#1677ff', borderRadius: 6 } }}>
      <AntdApp style={{ flex: 1, display: 'flex', flexDirection: 'column', minHeight: 0 }}>
        <Title />
        <Routes>
          <Route path="/login" element={<LoginPage />} />
          <Route path="/" element={<Navigate to="/devices" replace />} />
          <Route path="/devices" element={<DevicePage />} />
          <Route path="/console" element={<ConsoleLayout />}>
            <Route index element={<ConsoleHome />} />
            <Route path="machine" element={<MachinePage />} />
            <Route path="groups" element={<GroupPage />} />
            <Route path="services" element={<ServicePage />} />
            <Route path="proxies" element={<ProxyPage />} />
            <Route path="firewall" element={<FirewallPage />} />
            <Route path="projects" element={<ProjectPage />} />
            <Route path="wars" element={<WarPage />} />
            <Route path="ssh" element={<SshPage />} />
            <Route path="manage" element={<ManagePage />} />
            <Route path="files" element={<SystemFilePage />} />
            <Route path="redis" element={<RedisPage />} />
            <Route path="rabbitmq" element={<RabbitmqPage />} />
            <Route path="nginx" element={<NginxPage />} />
            <Route path="static" element={<StaticPage />} />
          </Route>
          <Route path="/error/500" element={<ServerError />} />
          <Route path="/error/602" element={<RedisDisabledError />} />
          <Route path="/error/603" element={<RedisConfigError />} />
          <Route path="*" element={<NotFound />} />
        </Routes>
      </AntdApp>
    </ConfigProvider>
  )
}

export default App
