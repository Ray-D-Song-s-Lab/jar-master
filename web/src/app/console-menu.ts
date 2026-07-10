import type { ComponentType } from 'react'
import {
  ApiOutlined,
  AppstoreOutlined,
  CloudServerOutlined,
  CodeOutlined,
  ConsoleSqlOutlined,
  DesktopOutlined,
  FileOutlined,
  SafetyOutlined,
  SettingOutlined,
  ShareAltOutlined,
} from '@ant-design/icons'

export interface ConsoleMenuItem {
  tag: string
  name: string
  path: string
  icon: ComponentType
}

export const CONSOLE_MENU_ITEMS: ConsoleMenuItem[] = [
  { tag: 'Machine', name: '服务器监控', path: '/console/machine', icon: DesktopOutlined },
  { tag: 'JarManage', name: 'Jar包部署', path: '/console/projects', icon: CodeOutlined },
  { tag: 'WarManage', name: 'War包部署', path: '/console/wars', icon: CloudServerOutlined },
  { tag: 'Redis', name: 'Redis管理', path: '/console/redis', icon: AppstoreOutlined },
  { tag: 'Nginx', name: 'Nginx管理', path: '/console/nginx', icon: ApiOutlined },
  { tag: 'File', name: '文件管理', path: '/console/files', icon: FileOutlined },
  { tag: 'StaticDepoly', name: '静态部署', path: '/console/static', icon: AppstoreOutlined },
  { tag: 'DynamicProxy', name: '动态代理', path: '/console/proxies', icon: ShareAltOutlined },
  { tag: 'FireWall', name: '防火墙管理', path: '/console/firewall', icon: SafetyOutlined },
  { tag: 'Service', name: '服务管理', path: '/console/services', icon: SettingOutlined },
  { tag: 'WebSSH', name: 'SSH终端', path: '/console/ssh', icon: ConsoleSqlOutlined },
]

export function filterMenuItems(menuList: string) {
  const enabled = new Set(menuList.split(';').map(item => item.trim()).filter(Boolean))
  return CONSOLE_MENU_ITEMS.filter(item => enabled.has(item.tag))
}

export function findMenuItemByPath(path: string, menuItems = CONSOLE_MENU_ITEMS) {
  return menuItems.find(item => item.path === path)
}