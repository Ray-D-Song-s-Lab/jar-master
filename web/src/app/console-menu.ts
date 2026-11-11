export interface ConsoleMenuItem {
  tag: string
  name: string
  path: string
  icon: string
}

export const CONSOLE_MENU_ITEMS: ConsoleMenuItem[] = [
  { tag: 'Machine', name: '服务器监控', path: '/console/machine', icon: 'bi-display' },
  { tag: 'JarMaster', name: 'Jar包部署', path: '/console/projects', icon: 'bi-code-slash' },
  { tag: 'WarManage', name: 'War包部署', path: '/console/wars', icon: 'bi-cloud' },
  { tag: 'NativeService', name: '服务部署', path: '/console/native-services', icon: 'bi-cpu' },
  { tag: 'Redis', name: 'Redis管理', path: '/console/redis', icon: 'bi-grid' },
  { tag: 'RabbitMQ', name: 'RabbitMQ', path: '/console/rabbitmq', icon: 'bi-grid-3x3-gap' },
  { tag: 'MySQL', name: 'MySQL', path: '/console/mysql', icon: 'bi-database' },
  { tag: 'PostgreSQL', name: 'PostgreSQL', path: '/console/postgres', icon: 'bi-database-fill' },
  { tag: 'Nginx', name: 'Nginx管理', path: '/console/nginx', icon: 'bi-hdd-network' },
  { tag: 'File', name: '文件管理', path: '/console/files', icon: 'bi-file-earmark' },
  { tag: 'StaticDepoly', name: '静态部署', path: '/console/static', icon: 'bi-folder2-open' },
  { tag: 'DynamicProxy', name: '动态代理', path: '/console/proxies', icon: 'bi-share' },
  { tag: 'FireWall', name: '防火墙管理', path: '/console/firewall', icon: 'bi-shield-check' },
  { tag: 'Service', name: '服务管理', path: '/console/services', icon: 'bi-gear' },
  { tag: 'WebSSH', name: 'SSH终端', path: '/console/ssh', icon: 'bi-terminal' },
]

export const EXTRA_CONSOLE_MENU_ITEMS: ConsoleMenuItem[] = [
  { tag: 'Groups', name: '分类管理', path: '/console/groups', icon: 'bi-people' },
  { tag: 'Manage', name: '导入导出', path: '/console/manage', icon: 'bi-box-arrow-in-down' },
]

export function getConsoleMenuItems() {
  return [...CONSOLE_MENU_ITEMS, ...EXTRA_CONSOLE_MENU_ITEMS]
}

export function findMenuItemByPath(path: string, menuItems: ConsoleMenuItem[]) {
  return menuItems.find(item => item.path === path)
}
