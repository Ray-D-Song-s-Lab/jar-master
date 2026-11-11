import type { ComponentType, ReactNode } from 'react'
import { MachinePage } from '../features/machine/machine-page.tsx'
import { ProjectPage } from '../features/projects/project-page.tsx'
import { NativeServicePage } from '../features/native-services/native-service-page.tsx'
import { WarPage } from '../features/wars/war-page.tsx'
import { RedisPage } from '../features/redis/redis-page.tsx'
import { RabbitmqPage } from '../features/rabbitmq/rabbitmq-page.tsx'
import { MysqlPage } from '../features/database/mysql-page.tsx'
import { PostgresPage } from '../features/database/postgres-page.tsx'
import { NginxPage } from '../features/nginx/nginx-page.tsx'
import { SystemFilePage } from '../features/files/system-file-page.tsx'
import { StaticPage } from '../features/static/static-page.tsx'
import { ProxyPage } from '../features/proxies/proxy-page.tsx'
import { FirewallPage } from '../features/firewall/firewall-page.tsx'
import { ServicePage } from '../features/services/service-page.tsx'
import { SshPage } from '../features/ssh/ssh-page.tsx'
import { GroupPage } from '../features/groups/group-page.tsx'
import { ManagePage } from '../features/manage/manage-page.tsx'

const PAGE_COMPONENTS: Record<string, ComponentType> = {
  Machine: MachinePage,
  JarMaster: ProjectPage,
  WarManage: WarPage,
  NativeService: NativeServicePage,
  Redis: RedisPage,
  RabbitMQ: RabbitmqPage,
  MySQL: MysqlPage,
  PostgreSQL: PostgresPage,
  Nginx: NginxPage,
  File: SystemFilePage,
  StaticDepoly: StaticPage,
  DynamicProxy: ProxyPage,
  FireWall: FirewallPage,
  Service: ServicePage,
  WebSSH: SshPage,
  Groups: GroupPage,
  Manage: ManagePage,
}

export function renderConsolePage(tag: string): ReactNode {
  const Component = PAGE_COMPONENTS[tag]
  return Component ? <Component /> : null
}