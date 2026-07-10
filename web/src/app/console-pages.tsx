import type { ComponentType, ReactNode } from 'react'
import { MachinePage } from '../features/machine/machine-page.tsx'
import { ProjectPage } from '../features/projects/project-page.tsx'
import { WarPage } from '../features/wars/war-page.tsx'
import { RedisPage } from '../features/redis/redis-page.tsx'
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
  JarManage: ProjectPage,
  WarManage: WarPage,
  Redis: RedisPage,
  Nginx: NginxPage,
  File: SystemFilePage,
  StaticDepoly: StaticPage,
  DynamicProxy: ProxyPage,
  FireWall: FirewallPage,
  Service: ServicePage,
  WebSSH: SshPage,
}

const EXTRA_PAGE_COMPONENTS: Record<string, ComponentType> = {
  '/console/groups': GroupPage,
  '/console/manage': ManagePage,
}

const EXTRA_PAGE_LABELS: Record<string, string> = {
  '/console/groups': '分类管理',
  '/console/manage': '导入导出',
}

export function isExtraConsolePath(path: string) {
  return path in EXTRA_PAGE_COMPONENTS
}

export function getExtraPageLabel(path: string) {
  return EXTRA_PAGE_LABELS[path] ?? path
}

export function renderConsolePage(tag: string): ReactNode {
  const Component = PAGE_COMPONENTS[tag]
  return Component ? <Component /> : null
}

export function renderConsolePageByPath(path: string): ReactNode {
  const Component = EXTRA_PAGE_COMPONENTS[path]
  return Component ? <Component /> : null
}