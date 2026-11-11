import { useDocumentTitle } from '@uidotdev/usehooks'
import { Navigate, Route, Routes } from 'react-router'
import { ConsoleLayout } from './app/console-layout.tsx'
import { ConsoleHome, NotFound, RedisConfigError, RedisDisabledError, ServerError } from './app/pages.tsx'
import { ToastProvider } from './features/shared/toast-provider.tsx'
import { DevicePage } from './features/devices/device-page.tsx'
import { MachinePage } from './features/machine/machine-page.tsx'
import { GroupPage } from './features/groups/group-page.tsx'
import { ServicePage } from './features/services/service-page.tsx'
import { ProxyPage } from './features/proxies/proxy-page.tsx'
import { FirewallPage } from './features/firewall/firewall-page.tsx'
import { ProjectPage } from './features/projects/project-page.tsx'
import { NativeServicePage } from './features/native-services/native-service-page.tsx'
import { WarPage } from './features/wars/war-page.tsx'
import { SshPage } from './features/ssh/ssh-page.tsx'
import { ManagePage } from './features/manage/manage-page.tsx'
import { SystemFilePage } from './features/files/system-file-page.tsx'
import { RabbitmqPage } from './features/rabbitmq/rabbitmq-page.tsx'
import { RedisPage } from './features/redis/redis-page.tsx'
import { MysqlPage } from './features/database/mysql-page.tsx'
import { PostgresPage } from './features/database/postgres-page.tsx'
import { NginxPage } from './features/nginx/nginx-page.tsx'
import { StaticPage } from './features/static/static-page.tsx'
import { LoginPage } from './features/auth/login-page.tsx'

function Title() {
  useDocumentTitle('JarMaster')
  return null
}

function App() {
  return (
    <ToastProvider>
      <div className="d-flex flex-column flex-fill min-vh-0">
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
            <Route path="native-services" element={<NativeServicePage />} />
            <Route path="ssh" element={<SshPage />} />
            <Route path="manage" element={<ManagePage />} />
            <Route path="files" element={<SystemFilePage />} />
            <Route path="redis" element={<RedisPage />} />
            <Route path="rabbitmq" element={<RabbitmqPage />} />
            <Route path="mysql" element={<MysqlPage />} />
            <Route path="postgres" element={<PostgresPage />} />
            <Route path="nginx" element={<NginxPage />} />
            <Route path="static" element={<StaticPage />} />
          </Route>
          <Route path="/error/500" element={<ServerError />} />
          <Route path="/error/602" element={<RedisDisabledError />} />
          <Route path="/error/603" element={<RedisConfigError />} />
          <Route path="*" element={<NotFound />} />
        </Routes>
      </div>
    </ToastProvider>
  )
}

export default App
